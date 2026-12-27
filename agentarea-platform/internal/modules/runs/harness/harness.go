// Package harness runs a harness client's turns on a machine (ADR-0076). The
// control plane dials one socket per bound client over the machine's tunnel;
// turns are assigned over it as they are queued, and what the CLI does streams
// back as it happens. Codex runs as `codex app-server`, Claude Code in
// stream-json mode, an ACP harness over the Agent Client Protocol, so a turn
// can be stopped, steered and paused for a person's approval. The CLI keeps
// its own conversation; the platform keeps the session id. Each turn comes
// with a token that acts for the turn's actor until the turn ends; the CLI
// reaches the client's tools through a relay on this machine that adds it, so
// the token is never in the CLI's config, its environment or anything its
// commands can read (agentarea-cli/source/commands/runner.ts).
package harness

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ACPCommands are the harnesses that speak the Agent Client Protocol, by the command that starts them in it.
var ACPCommands = map[string][]string{ //nolint:gochecknoglobals // the catalog of ACP harnesses, part of the package's API
	"opencode": {"opencode", "acp"},
	"gemini":   {"gemini", "--acp"},
	"qwen":     {"qwen", "--acp"},
	"goose":    {"goose", "acp"},
	"cursor":   {"cursor-agent", "acp"},
}

const (
	kindCodex  = "codex"
	kindClaude = "claude"
	// customACP is a harness of any other ACP command, the one the machine is configured with.
	customACP = "acp"

	version = "runner/2"
	// requestTimeout is how long a request to a CLI may go unanswered.
	requestTimeout = 60 * time.Second
	// cancelGrace is how long a stopped turn's CLI may take to stop before the machine stops it itself.
	cancelGrace       = 10 * time.Second
	permissionProfile = "agentarea_task"
	// mcpServerName is the client's tools on the platform, as the CLI names them.
	mcpServerName = "agentarea"
	// stoppedToolOutput is what a turn's tool call left unanswered when the turn stopped.
	stoppedToolOutput = "Stopped before it finished."
	stderrTail        = 4000
)

// Known reports whether a machine can serve clients of this kind.
func Known(kind string) bool {
	if kind == kindCodex || kind == kindClaude || kind == customACP {
		return true
	}
	_, ok := ACPCommands[kind]
	return ok
}

// acpCommand is the command an ACP harness's turns run.
func acpCommand(kind string, custom []string) ([]string, error) {
	if kind == customACP {
		if len(custom) == 0 {
			return nil, errors.New("an acp harness needs a command, the ACP command its turns run")
		}
		return custom, nil
	}
	command, ok := ACPCommands[kind]
	if !ok {
		return nil, fmt.Errorf("%s is not an ACP harness", kind)
	}
	return command, nil
}

func idSegment() *regexp.Regexp { return regexp.MustCompile(`^[\w-]{1,64}$`) }

func hostShape() *regexp.Regexp {
	return regexp.MustCompile(`(?i)^(\*\.)?[a-z\d]([a-z\d-]*[a-z\d])?(\.[a-z\d]([a-z\d-]*[a-z\d])?)*$`)
}

func clientMCPPath() *regexp.Regexp { return regexp.MustCompile(`^/mcp/clients/[\w-]{1,64}$`) }

// turnAssign is a turn as the platform assigns it.
type turnAssign struct {
	TurnID      string  `json:"turn_id"`
	TaskID      string  `json:"task_id"`
	AgentID     string  `json:"agent_id"`
	Iteration   int     `json:"iteration"`
	Message     string  `json:"message"`
	SessionID   *string `json:"session_id"`
	RequestedBy string  `json:"requested_by"`
	Actor       struct {
		Type string `json:"type"`
		ID   string `json:"id"`
	} `json:"actor"`
	Model           *string `json:"model"`
	ReasoningEffort *string `json:"reasoning_effort"`
	Instructions    *string `json:"instructions"`
	// AllowDomains are hosts the client allows the CLI's sandbox, beside the machine's.
	AllowDomains []string `json:"allow_domains"`
	// Sandbox on, every command the CLI runs sees only its task's folder and
	// the network only to the allowed hosts; anything beyond waits for a
	// person's approval. Off, commands run unconfined. Absent counts as on.
	Sandbox *bool `json:"sandbox"`
	// Folder is the key of the owner's folder the task works in, on a personal machine;
	// absent, the task has a folder of its own under the root.
	Folder *string `json:"folder"`
	// Token acts for the turn's actor on the client's MCP endpoint until the turn ends.
	Token string `json:"token"`
	// MCPPath is the client's MCP endpoint, relative to the platform's API.
	MCPPath string `json:"mcp_path"`
}

// sandboxed reports whether the turn's commands run sandboxed; a platform that does not say keeps them so.
func sandboxed(a *turnAssign) bool { return a.Sandbox == nil || *a.Sandbox }

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// logged is a value from the platform, made safe to put on one log line.
func logged(v any) string {
	return strings.NewReplacer("\r", " ", "\n", " ", " ", " ", " ", " ").Replace(fmt.Sprint(v))
}

// checkedAssign is the turn the platform assigned, checked before its ids name folders or URLs.
func checkedAssign(frame map[string]any) (*turnAssign, error) {
	id := idSegment()
	for _, field := range []string{"turn_id", "task_id", "agent_id", "requested_by"} {
		v, ok := frame[field].(string)
		if !ok || !id.MatchString(v) {
			return nil, fmt.Errorf("turn.assign has an invalid %s", field)
		}
	}
	if p, ok := frame["mcp_path"].(string); !ok || !clientMCPPath().MatchString(p) {
		return nil, errors.New("turn.assign has an invalid mcp_path")
	}
	if _, err := checkedDomains(frame["allow_domains"]); err != nil {
		return nil, err
	}
	if v := frame["folder"]; v != nil {
		if s, ok := v.(string); !ok || !id.MatchString(s) {
			return nil, errors.New("turn.assign has an invalid folder")
		}
	}
	raw, err := json.Marshal(frame)
	if err != nil {
		return nil, err
	}
	var a turnAssign
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, fmt.Errorf("turn.assign is malformed: %w", err)
	}
	return &a, nil
}

// checkedDomains are hosts for the sandbox's allowlist; anything else would be written into the CLI's config.
func checkedDomains(v any) ([]string, error) {
	var domains []string
	switch d := v.(type) {
	case []string:
		domains = d
	case []any:
		for _, e := range d {
			s, ok := e.(string)
			if !ok {
				return nil, invalidDomains(v)
			}
			domains = append(domains, s)
		}
	default:
		return nil, invalidDomains(v)
	}
	host := hostShape()
	for _, d := range domains {
		if !host.MatchString(d) {
			return nil, invalidDomains(v)
		}
	}
	return domains, nil
}

func invalidDomains(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("invalid allowed domains: %w", err)
	}
	return fmt.Errorf("invalid allowed domains: %s", logged(string(b)))
}

// body is a `turn.event` body, discriminated on kind.
type body = map[string]any

// approvalAsk is what an `approval.request` asks a person.
type approvalAsk struct {
	RequestID string
	ItemID    any
	Kind      string
	ToolName  string
	Arguments map[string]any
	Reason    any
}

// outcome is how a turn ended, beside its status.
type outcome struct {
	response  *string
	err       *string
	sessionID string
}

func failure(msg string) outcome { return outcome{err: &msg} }

// sink is what a running turn reports to the platform.
type sink interface {
	started(sessionID string)
	event(b body)
	approval(ask approvalAsk)
	steered(messageID string, accepted bool)
	finished(status string, o outcome)
}

// control is a running turn, as the platform drives it.
type control interface {
	steer(messageID, text string)
	cancel()
	decide(requestID string, approved bool)
}

const (
	statusCompleted   = "completed"
	statusFailed      = "failed"
	statusInterrupted = "interrupted"
)

// text is a decoded JSON value as a string; null is empty.
func text(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(t)
	default:
		b, err := json.Marshal(t)
		if err != nil {
			return fmt.Sprint(t)
		}
		return string(b)
	}
}

func obj(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func list(v any) []any {
	l, _ := v.([]any)
	return l
}

// stringOrNil keeps a string the protocol takes as a nullable string, else null.
func stringOrNil(v any) any {
	if s, ok := v.(string); ok {
		return s
	}
	return nil
}

func decodeObject(raw json.RawMessage) map[string]any {
	var m map[string]any
	if len(raw) == 0 || json.Unmarshal(raw, &m) != nil || m == nil {
		return map[string]any{}
	}
	return m
}
