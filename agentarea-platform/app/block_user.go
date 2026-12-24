package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes"
	governanceapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/governance/api"
)

// runBlockUser shuts a person out: every credential they hold is refused from
// the next request on, and their sign-in, sessions and OAuth grants are ended.
// Each step is tried whatever the others did, and running it again is safe.
// --undo lets them back in. Both leave a row in the audit trail of the person's
// own workspace.
func (b *Build) runBlockUser(ctx context.Context, args []string) error {
	usage := fmt.Errorf("%w: block-user <user id> --reason <why> [--undo]", ErrUsage)
	fs := flag.NewFlagSet("block-user", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	reason := fs.String("reason", "", "why, for the audit trail")
	undo := fs.Bool("undo", false, "let the person back in")
	if len(args) == 0 {
		return usage
	}
	id, err := uuid.Parse(args[0])
	if err != nil {
		return usage
	}
	if err := fs.Parse(args[1:]); err != nil || fs.NArg() > 0 || strings.TrimSpace(*reason) == "" {
		return usage
	}
	return b.runParts(ctx, "block-user", parts{job: func(ctx context.Context, m *moduleSet) error {
		if *undo {
			return b.unblockUser(ctx, m, id.String(), *reason)
		}
		return b.blockUser(ctx, m, id.String(), *reason)
	}})
}

func (b *Build) blockUser(ctx context.Context, m *moduleSet, userID, reason string) error {
	keys, blockErr := m.identity.BlockUser(ctx, userID, reason)
	failed := errors.Join(blockErr, m.connections.RevokeUserGrants(ctx, userID))
	outcome := "blocked"
	if failed != nil {
		outcome = "incomplete"
	}
	auditErr := m.auditOperator(ctx, userID, "account.block", map[string]any{"reason": reason, "api_keys_off": keys, "outcome": outcome})
	_, _ = fmt.Fprintf(b.stdout, "%s: %s; %d API keys turned off\n", userID, outcome, keys)
	return errors.Join(failed, auditErr, b.printWorkOf(ctx, m, userID))
}

// printWorkOf says what a block leaves going: it refuses the person, and does
// not stop what they started.
func (b *Build) printWorkOf(ctx context.Context, m *moduleSet, userID string) error {
	ids, err := m.identity.WorkspaceIDsOf(ctx, userID)
	if err != nil {
		return fmt.Errorf("list their workspaces: %w", err)
	}
	for _, id := range ids {
		ws, err := scope.NewWorkspace(id, "")
		if err != nil {
			return err
		}
		work, err := lateMemberWork{m}.Count(ctx, ws, userID)
		if err != nil {
			return fmt.Errorf("count their work in workspace %s: %w", id, err)
		}
		if work.Runs+work.Triggers+work.StreamSources > 0 {
			_, _ = fmt.Fprintf(b.stdout, "still going in workspace %s: %d runs, %d triggers, %d stream sources\n", id, work.Runs, work.Triggers, work.StreamSources)
		}
	}
	machines, err := dataplanes.MachinesJoinedBy(ctx, m.db, userID)
	if err != nil {
		return fmt.Errorf("list their machines: %w", err)
	}
	for _, d := range machines {
		_, _ = fmt.Fprintf(b.stdout, "still connected to workspace %s: machine %s (%s)\n", d.WorkspaceID, d.ID, d.Name)
	}
	return nil
}

func (b *Build) unblockUser(ctx context.Context, m *moduleSet, userID, reason string) error {
	was, err := m.identity.UnblockUser(ctx, userID)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(b.stdout, "%s: let back in (was blocked: %t); API keys turned off stay off\n", userID, was)
	return m.auditOperator(ctx, userID, "account.unblock", map[string]any{"reason": reason})
}

// auditOperator records what an operator did to userID from the command line.
func (m *moduleSet) auditOperator(ctx context.Context, userID, action string, meta map[string]any) error {
	ws, err := scope.NewWorkspace(userID, "")
	if err != nil {
		return err
	}
	return m.governance.RecordAudit(ctx, ws, governanceapi.AuditRecord{EventID: uuid.NewString(), Action: action,
		ResourceType: "user", ResourceID: userID, ActorType: "operator", ActorID: "operator", Metadata: meta})
}
