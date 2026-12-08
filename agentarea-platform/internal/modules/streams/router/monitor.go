package router

import (
	"context"
	"fmt"

	runsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/service"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/store"
)

// MonitorHandler queues the event into the run the monitor watches for; a run
// that has ended takes its monitor with it.
type MonitorHandler struct{ d Deps }

func (h *MonitorHandler) Prepare(ctx context.Context, sub domain.Subscription, e domain.Event) (Finish, error) {
	if sub.TaskID == nil {
		return nil, fmt.Errorf("monitor subscription %s names no task", sub.ID)
	}
	ws, err := subWorkspace(sub)
	if err != nil {
		return nil, err
	}
	claim := &followUpClaim{d: h.d, ws: ws, cause: store.CauseOf(sub, e), createdBy: sub.CreatedBy}
	if done, err := claim.deliveredTo(ctx); err != nil {
		return nil, err
	} else if done != nil {
		reason := "already queued into running task " + *done
		return settled(store.Result{Verdict: domain.VerdictReacted, Reason: &reason, TaskID: done}), nil
	}
	if own := taskOf(e.SourceType, e.Subject); own == *sub.TaskID {
		return settled(skippedResult("the event comes from the run this monitor watches for")), nil
	}
	if limit := h.d.Settings.ForwardDepth; e.Depth+1 > limit {
		return settled(skippedResult(depthExceeded(e.Depth+1, limit))), nil
	}
	svc := h.d.Service
	name, err := svc.StreamName(ctx, ws, e.StreamID)
	if err != nil {
		return nil, err
	}
	body, err := svc.EventBody(ctx, e)
	if err != nil {
		return nil, err
	}
	text, err := service.MonitorNotice(sub.ID, service.StreamTriggerEvent(e, name, body))
	if err != nil {
		return nil, err
	}
	res, err := svc.NotifyRun(ctx, ws, runsapi.RunNotice{TaskID: *sub.TaskID, MonitorID: sub.ID, Stream: name, Message: text, Claim: claim})
	if err != nil {
		return nil, err
	}
	if res.Ended {
		if err := svc.EndMonitor(ctx, sub); err != nil {
			return nil, err
		}
		return settled(skippedResult("the run this monitor watched for has ended")), nil
	}
	if !res.Delivered {
		return nil, fmt.Errorf("run %s has not started yet; the event is retried", *sub.TaskID)
	}
	reason := "queued into running task " + *sub.TaskID
	return settled(store.Result{Verdict: domain.VerdictReacted, Reason: &reason, TaskID: sub.TaskID}), nil
}
