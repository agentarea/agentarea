package harness

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// uploadTimeout bounds one task file's upload on the default client.
const uploadTimeout = 10 * time.Minute

// readLimit is the largest frame the platform sends a machine.
const readLimit = 16 << 20

// Config is a machine's harness setup.
type Config struct {
	API          *url.URL // the platform's API base: the relay's target and the uploads'
	Key          string   // the machine's key, for uploads
	Root         string   // the machine's harness data: tasks/, profiles/
	LoginFrom    string   // where the person's CLI logins are (empty: none)
	Hidden       []string // more folders no turn may reach: the machine's own state, its key
	AllowDomains []string // hosts every sandboxed turn may reach, beside the client's
	Capacity     int      // turns one client runs at once (default 1)
	Harnesses    []string // the kinds this machine runs
	ACPCommand   []string // the command of the custom `acp` harness
	PassEnv      []string // env vars an ACP harness keeps
	// AllowUnsandboxed lets a client with its sandbox off run turns here, out of reach of nothing
	// the machine's user may touch: its key and state included.
	AllowUnsandboxed bool
	// Personal: the machine is its owner's own, and the platform gives it no turn but the
	// owner's. Claude Code may run there in its own command sandbox, which a command leaves
	// only with the owner's approval, on the owner's own login.
	Personal bool
	// Folders is a JSON file of the owner's folders by key: tasks that name one work in it,
	// and nothing of it is uploaded. Only on a personal machine.
	Folders string
	HTTP    *http.Client // for uploads; nil: a default with a timeout
	Log     *slog.Logger
}

// Machine serves the sockets of the harness clients bound to this machine,
// one runner per client that outlives its sockets, and one MCP relay for all.
type Machine struct {
	cfg              Config
	log              *slog.Logger
	relay            *mcpRelay
	requirementsFile string
	ctx              context.Context
	cancel           context.CancelFunc

	mu         sync.Mutex
	started    bool
	closed     bool
	runners    map[string]*runner
	acpReports map[string]*runnerReport
}

// New checks cfg and makes a machine; Start it before it serves a socket.
func New(cfg Config) (*Machine, error) {
	if cfg.API == nil || cfg.API.Scheme == "" || cfg.API.Host == "" {
		return nil, errors.New("harness: the platform's API URL is required")
	}
	if cfg.Root == "" {
		return nil, errors.New("harness: a root folder is required")
	}
	if cfg.Folders != "" && !cfg.Personal {
		return nil, errors.New("harness: only a personal machine works in its owner's folders")
	}
	if len(cfg.Harnesses) == 0 {
		return nil, errors.New("harness: the machine runs no harness")
	}
	for _, kind := range cfg.Harnesses {
		if !Known(kind) {
			return nil, fmt.Errorf("harness: %q is not a harness this machine can run", kind)
		}
		if kind != kindCodex && kind != kindClaude {
			// A custom harness without a command stops here, not at its first turn.
			if _, err := acpCommand(kind, cfg.ACPCommand); err != nil {
				return nil, fmt.Errorf("harness: %w", err)
			}
		}
	}
	if cfg.Capacity == 0 {
		cfg.Capacity = 1
	}
	if cfg.Capacity < 1 || cfg.Capacity > 16 {
		return nil, errors.New("harness: capacity must be 1 to 16")
	}
	if _, err := checkedDomains(cfg.AllowDomains); err != nil {
		return nil, fmt.Errorf("harness: %w", err)
	}
	if cfg.HTTP == nil {
		cfg.HTTP = &http.Client{Timeout: uploadTimeout}
	}
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	ctx, cancel := context.WithCancel(context.Background())
	m := &Machine{cfg: cfg, log: cfg.Log, requirementsFile: codexRequirementsFile, ctx: ctx, cancel: cancel,
		runners: map[string]*runner{}, acpReports: map[string]*runnerReport{}}
	relay, err := newRelay(cfg.API, m.turnOf, cfg.Log)
	if err != nil {
		cancel()
		return nil, err
	}
	m.relay = relay
	return m, nil
}

// Start opens the MCP relay and asks each ACP harness for its models.
func (m *Machine) Start(ctx context.Context) error {
	if err := m.relay.listen(); err != nil {
		return fmt.Errorf("harness: the MCP relay: %w", err)
	}
	for _, kind := range m.cfg.Harnesses {
		switch kind {
		case kindCodex:
			if m.cfg.Personal {
				continue // no managed proxy: a command that needs the network asks to leave the sandbox
			}
			req, err := codexRequirements(m.requirementsFile)
			if err != nil {
				m.log.Warn("Could not read Codex requirements; sandboxed Codex turns fail", "file", m.requirementsFile, "error", err.Error())
			} else if !managesNetwork(req) {
				m.log.Warn(requirementsMissing + "; until then its sandboxed turns fail.")
			}
		case kindClaude:
		default:
			report, err := acpRunnerReport(ctx, &m.cfg, kind, m.log)
			if err != nil {
				m.log.Warn("Could not ask the ACP harness for its models", "harness", kind, "error", err.Error())
				continue
			}
			m.mu.Lock()
			m.acpReports[kind] = report
			m.mu.Unlock()
		}
	}
	m.mu.Lock()
	m.started = true
	m.mu.Unlock()
	m.log.Info("Harnesses ready", "harnesses", m.cfg.Harnesses, "root", m.cfg.Root, "api", m.cfg.API.String())
	return nil
}

// Serve upgrades r to the socket of client clientID whose kind is kind and runs it until it closes.
func (m *Machine) Serve(w http.ResponseWriter, r *http.Request, clientID, kind string) {
	if !slices.Contains(m.cfg.Harnesses, kind) {
		http.Error(w, fmt.Sprintf("this machine does not run %s clients", kind), http.StatusConflict)
		return
	}
	m.mu.Lock()
	if !m.started || m.closed {
		m.mu.Unlock()
		http.Error(w, "this machine is not serving harnesses", http.StatusServiceUnavailable)
		return
	}
	run, ok := m.runners[clientID]
	if !ok {
		run = newRunner(m, clientID, kind)
		m.runners[clientID] = run
	}
	m.mu.Unlock()
	if run.kind != kind {
		http.Error(w, fmt.Sprintf("client %s runs %s on this machine, not %s", clientID, run.kind, kind), http.StatusConflict)
		return
	}
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		m.log.Error("Could not accept the client's socket", "client_id", clientID, "error", err.Error())
		return
	}
	ws.SetReadLimit(readLimit)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	stop := context.AfterFunc(m.ctx, cancel)
	defer stop()
	run.serve(ctx, ws)
}

// Close stops every turn's CLI and the relay.
func (m *Machine) Close() error {
	m.mu.Lock()
	m.closed = true
	runners := make([]*runner, 0, len(m.runners))
	for _, r := range m.runners {
		runners = append(runners, r)
	}
	m.mu.Unlock()
	m.cancel()
	for _, r := range runners {
		r.stopAll()
	}
	return m.relay.close()
}

func (m *Machine) report(kind string) *runnerReport {
	if kind == kindCodex {
		report, err := codexRunnerReport(m.cfg.LoginFrom)
		if err != nil {
			m.log.Warn("Could not read the models Codex offers", "error", err.Error())
		}
		return report
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.acpReports[kind]
}

// turnOf is the running turn of a task on any client of this machine.
func (m *Machine) turnOf(taskID string) *turnAssign {
	m.mu.Lock()
	runners := make([]*runner, 0, len(m.runners))
	for _, r := range m.runners {
		runners = append(runners, r)
	}
	m.mu.Unlock()
	for _, r := range runners {
		if a := r.turnOf(taskID); a != nil {
			return a
		}
	}
	return nil
}
