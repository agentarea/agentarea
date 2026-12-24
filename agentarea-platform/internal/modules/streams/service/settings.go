package service

import (
	"errors"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/config"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
)

// LoadSettings reads the event limits over DefaultSettings. Partitions and Retention belong to the
// broker's and the read model's config; the caller fills them in.
func LoadSettings(l *config.Loader) Settings {
	s := DefaultSettings()
	s.WriteQuota = l.IntEnv("AGENTAREA_EVENT_WRITE_QUOTA", s.WriteQuota)
	s.ForwardDepth = l.IntEnv("AGENTAREA_EVENT_FORWARD_DEPTH", s.ForwardDepth)
	s.MaxAttempts = l.IntEnv("AGENTAREA_EVENT_MAX_ATTEMPTS", s.MaxAttempts)
	s.BatchMaxEvents = l.IntEnv("AGENTAREA_TRIGGER_BATCH_MAX_EVENTS", s.BatchMaxEvents)
	s.Daily = domain.DailyLimits{
		Source:    l.IntEnv("AGENTAREA_EVENT_SOURCE_DAILY_QUOTA", 0),
		Workspace: l.IntEnv("AGENTAREA_EVENT_DAILY_QUOTA", 0),
	}
	for name, v := range map[string]int{
		"AGENTAREA_EVENT_WRITE_QUOTA": s.WriteQuota, "AGENTAREA_EVENT_FORWARD_DEPTH": s.ForwardDepth,
		"AGENTAREA_EVENT_MAX_ATTEMPTS": s.MaxAttempts, "AGENTAREA_TRIGGER_BATCH_MAX_EVENTS": s.BatchMaxEvents,
	} {
		if v < 1 {
			l.Fail(name, errors.New("must be at least 1"))
		}
	}
	for name, v := range map[string]int{
		"AGENTAREA_EVENT_SOURCE_DAILY_QUOTA": s.Daily.Source, "AGENTAREA_EVENT_DAILY_QUOTA": s.Daily.Workspace,
	} {
		if v < 0 {
			l.Fail(name, errors.New("must not be negative; 0 is no limit"))
		}
	}
	return s
}
