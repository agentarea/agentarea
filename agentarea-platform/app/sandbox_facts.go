package app

import (
	"context"
	"errors"
	"log/slog"

	kevents "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/lifecycle"
)

// sandboxTaskFacts is the sandbox manager reading the platform's task events in its own group,
// to end the lease of a sandbox its task no longer needs.
func sandboxTaskFacts(sub kevents.GroupSubscriber, h kevents.Handler, log *slog.Logger) lifecycle.Component {
	var running kevents.Subscription
	return lifecycle.Func("sandbox task facts",
		func(ctx context.Context) error {
			s, err := sub.SubscribeMany(context.WithoutCancel(ctx), []string{kevents.TaskEvents}, kevents.SandboxesGroup, h,
				kevents.DeadLetterTopic(kevents.TaskEvents, kevents.SandboxesGroup),
				func(ctx context.Context, e kevents.IntegrationEvent) error {
					log.WarnContext(ctx, "A task event did not shorten its sandbox's lease after the delivery limit; the lease ends on its own",
						"event_id", e.ID, "type", e.Type, "task_id", e.Subject)
					return nil
				})
			if err != nil {
				return err
			}
			running = s
			return nil
		},
		func(ctx context.Context) error {
			if running == nil {
				return nil
			}
			err := running.Stop(ctx)
			running = nil
			if errors.Is(err, context.Canceled) {
				return nil
			}
			return err
		})
}
