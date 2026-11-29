package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	runsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
)

// MaxMonitorsPerTask caps the monitors one run holds at once.
const MaxMonitorsPerTask = 10

// Monitor is a run's watch on a stream.
type Monitor struct {
	ID         string
	StreamID   string
	StreamName string
	Filter     map[string]any
}

// CreateMonitor subscribes the calling run, taskID, to the events of the stream
// named or identified by ref that pass filter. The caller must be able to read it.
func (s *Service) CreateMonitor(ctx context.Context, taskID, ref string, filter domain.EventFilter) (Monitor, error) {
	c, err := callerOf(ctx)
	if err != nil {
		return Monitor{}, err
	}
	task, err := uuid.Parse(taskID)
	if err != nil {
		return Monitor{}, domain.Fail(domain.ErrMonitorRefused, "Only a running task can monitor a stream")
	}
	var out Monitor
	err = s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, sess db.Session) error {
		found, err := s.findStream(ctx, sess, ref)
		if err != nil {
			return err
		}
		if err := s.perms.Require(ctx, c, "read", "stream", found.ID); err != nil {
			return err
		}
		held, err := s.ss.MonitorsOfTask(ctx, sess, task)
		if err != nil {
			return err
		}
		if len(held) >= MaxMonitorsPerTask {
			return domain.Fail(domain.ErrMonitorRefused, fmt.Sprintf("This run already monitors %d streams; stop one first", MaxMonitorsPerTask))
		}
		id := task.String()
		sub, err := s.ss.InsertSubscription(ctx, sess, domain.Subscription{
			ID: uuid.NewString(), StreamID: found.ID, Kind: domain.SubMonitor, Filter: filter.Dump(),
			Status: domain.SubActive, TaskID: &id, CreatedBy: c.UserID,
		}, s.now())
		if err != nil {
			return err
		}
		out = Monitor{ID: sub.ID, StreamID: found.ID, StreamName: found.Name, Filter: sub.Filter}
		return subscriptionsChanged(ctx, sess, c.UserID, found.ID)
	})
	if err != nil {
		return Monitor{}, err
	}
	ended, err := s.taskEnded(ctx, c.Workspace, taskID)
	if err != nil || !ended {
		return out, err
	}
	if _, err := s.StopMonitor(ctx, taskID, out.ID); err != nil {
		return Monitor{}, err
	}
	return Monitor{}, domain.Fail(domain.ErrMonitorRefused, "This task has already ended, so it cannot monitor a stream")
}

// taskEnded reads, after the monitor is stored, whether its task already ended: a task that
// ended before then had its monitors removed already, so this one would stay behind.
func (s *Service) taskEnded(ctx context.Context, ws scope.Workspace, taskID string) (bool, error) {
	statuses, err := s.taskStatuses(ctx, ws, []string{taskID})
	if err != nil {
		return false, err
	}
	switch statuses[taskID] {
	case "completed", "failed", "cancelled", "blocked":
		return true, nil
	}
	return false, nil
}

// StopMonitor removes one of the run's monitors; false when the run holds no such monitor.
func (s *Service) StopMonitor(ctx context.Context, taskID, monitorID string) (bool, error) {
	c, err := callerOf(ctx)
	if err != nil {
		return false, err
	}
	task, err1 := uuid.Parse(taskID)
	id, err2 := uuid.Parse(monitorID)
	if err1 != nil || err2 != nil {
		return false, nil
	}
	var stopped bool
	err = s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, sess db.Session) error {
		stream, ok, err := s.ss.DeleteMonitor(ctx, sess, task, id)
		if err != nil || !ok {
			return err
		}
		stopped = true
		return subscriptionsChanged(ctx, sess, c.UserID, stream)
	})
	return stopped, err
}

// EndMonitor removes a monitor whose run has ended.
func (s *Service) EndMonitor(ctx context.Context, sub domain.Subscription) error {
	if sub.TaskID == nil {
		return fmt.Errorf("monitor %s names no task", sub.ID)
	}
	ws, err := scope.NewWorkspace(sub.WorkspaceID, "")
	if err != nil {
		return err
	}
	task, err1 := uuid.Parse(*sub.TaskID)
	id, err2 := uuid.Parse(sub.ID)
	if err1 != nil || err2 != nil {
		return fmt.Errorf("monitor %s: malformed ids", sub.ID)
	}
	return s.d.DB.Write(ctx, ws, func(ctx context.Context, sess db.Session) error {
		_, ok, err := s.ss.DeleteMonitor(ctx, sess, task, id)
		if err != nil || !ok {
			return err
		}
		return subscriptionsChanged(ctx, sess, sub.CreatedBy, sub.StreamID)
	})
}

// MonitorNotice is the message a monitor queues into its run for one event.
func MonitorNotice(monitorID string, ev TriggerEvent) (string, error) {
	lines := []string{"## A stream you monitor received an event", "- Monitor: " + monitorID}
	if ev.StreamName != nil {
		lines = append(lines, "- Stream: "+oneLine(*ev.StreamName))
	}
	if ev.Kind != nil {
		lines = append(lines, "- Event kind: "+senderValue(*ev.Kind))
	}
	if ev.Key != nil {
		lines = append(lines, "- Event key: "+senderValue(*ev.Key))
	}
	if ev.ReceivedAt != nil {
		lines = append(lines, "- Received: "+events.PyISO(ev.ReceivedAt.UTC()))
	}
	data, err := eventDataJSON(ev.Data)
	if err != nil {
		return "", err
	}
	lines = append(lines, "", untrustedDataNotice, "")
	if len(data) <= EventInlineLimitBytes {
		lines = append(lines, "Event data:", "```json", data, "```")
	} else {
		lines = append(lines, fmt.Sprintf("Event data: %d bytes of JSON, too large to quote here; read the event "+
			"with `stream_events_read_stream`. Its first %d bytes:", len(data), EventInlineLimitBytes),
			"```json", strings.ToValidUTF8(data[:EventInlineLimitBytes], ""), "```")
	}
	return strings.Join(lines, "\n"), nil
}

// NotifyRun hands a monitor's notice to the run it watches for.
func (s *Service) NotifyRun(ctx context.Context, ws scope.Workspace, n runsapi.RunNotice) (runsapi.NoticeResult, error) {
	if s.d.Tasks == nil {
		return runsapi.NoticeResult{}, errors.New("monitors need the runs task port")
	}
	return s.d.Tasks.Notify(ctx, ws, n)
}

// EndTaskMonitors removes every monitor of a task that completed, failed or was cancelled.
func (s *Service) EndTaskMonitors(ctx context.Context, e events.IntegrationEvent) error {
	if e.Type != TaskCompleted && e.Type != TaskFailed && e.Type != TaskCancelled {
		return nil
	}
	ws, taskID, err := TaskEventScope(e)
	if err != nil {
		return err
	}
	task := uuid.MustParse(taskID)
	return s.d.DB.Write(ctx, ws, func(ctx context.Context, sess db.Session) error {
		held, err := s.ss.MonitorsOfTask(ctx, sess, task)
		if err != nil {
			return err
		}
		for _, m := range held {
			stream, ok, err := s.ss.DeleteMonitor(ctx, sess, task, uuid.MustParse(m.ID))
			if err != nil {
				return err
			}
			if ok {
				if err := subscriptionsChanged(ctx, sess, m.CreatedBy, stream); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
