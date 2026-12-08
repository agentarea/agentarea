package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
)

// processorStderrMax is STDERR_MAX_BYTES.
const processorStderrMax = 4096

// processorGrace is how long past the code's own timeout a run may take to start and answer.
const processorGrace = 30 * time.Second

// Processors is SandboxCodeRunner over the manager's exec route.
func (s *Service) Processors() api.Processors { return processors{s} }

type processors struct{ s *Service }

func unavailableRun(format string, a ...any) error {
	return fmt.Errorf("%w: %s", api.ErrProcessorUnavailable, fmt.Sprintf(format, a...))
}

// Run is SandboxCodeRunner.run: one signed command in the session's sandbox, its output
// in the answer.
func (p processors) Run(ctx context.Context, workspaceID, session, command string, timeout time.Duration, maxOutputBytes int) (api.CodeRun, error) {
	s := p.s
	if strings.TrimRight(s.d.Manager.URL, "/") == "" {
		return api.CodeRun{}, unavailableRun("processors run in the sandbox; set AGENTAREA_MCP_MANAGER_URL")
	}
	seconds := int(math.Ceil(timeout.Seconds()))
	limit := time.Duration(seconds)*time.Second + processorGrace
	runCtx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	run, err := p.run(runCtx, workspaceID, session, command, seconds, maxOutputBytes)
	switch {
	case err == nil:
		return run, nil
	case ctx.Err() != nil:
		return api.CodeRun{}, ctx.Err()
	case errors.Is(runCtx.Err(), context.DeadlineExceeded):
		return api.CodeRun{}, unavailableRun("the sandbox did not answer within %.0fs", limit.Seconds())
	}
	s.d.Log.WarnContext(ctx, "processor session could not run", "session", session, "error", err)
	return api.CodeRun{}, unavailableRun("the sandbox could not run it: %v", err)
}

// execAnswer is POST /sandbox/exec's answer.
type execAnswer struct {
	ExitCode        int    `json:"exit_code"`
	Stdout          string `json:"stdout"`
	Stderr          string `json:"stderr"`
	StdoutTruncated bool   `json:"stdout_truncated"`
}

func (p processors) run(ctx context.Context, workspaceID, session, command string, seconds, maxOutputBytes int) (api.CodeRun, error) {
	s := p.s
	body, err := json.Marshal(map[string]any{
		"workspace_id": workspaceID,
		"task_id":      session,
		"command": map[string]any{
			"command_body":     command,
			"timeout_seconds":  seconds,
			"stdout_max_bytes": maxOutputBytes,
			"stderr_max_bytes": processorStderrMax,
		},
	})
	if err != nil {
		return api.CodeRun{}, err
	}
	h, err := s.execAuth(workspaceID, session, body)
	if err != nil {
		return api.CodeRun{}, err
	}
	h.Set("Content-Type", "application/json")
	resp, err := s.call(ctx, http.MethodPost, s.managerURL("/sandbox/exec", nil), h, body, 0)
	if err != nil {
		return api.CodeRun{}, err
	}
	if resp.Status != http.StatusOK {
		return api.CodeRun{}, fmt.Errorf("sandbox returned HTTP %d: %s", resp.Status, resp.text())
	}
	var answer execAnswer
	if err := json.Unmarshal(resp.Body, &answer); err != nil {
		return api.CodeRun{}, fmt.Errorf("invalid sandbox exec response: %w", err)
	}
	out := api.CodeRun{
		ExitCode: answer.ExitCode, StdoutTruncated: answer.StdoutTruncated,
		Stdout: strings.ToValidUTF8(answer.Stdout, string(utf8.RuneError)),
	}
	if answer.ExitCode != 0 {
		out.Stderr = strings.ToValidUTF8(answer.Stderr, string(utf8.RuneError))
	}
	return out, nil
}
