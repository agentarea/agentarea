package runs

import "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"

// TaskReads is the task statuses and costs other modules show.
func (m *Surface) TaskReads() api.TaskReads { return m.s }

// FiringTasks is what a trigger firing reads and restarts of its tasks.
func (m *Surface) FiringTasks() api.FiringTasks { return m.s }

// ClientTurns fails the turns in progress on a client a machine no longer runs.
func (m *Surface) ClientTurns() api.ClientTurns { return m.s }
