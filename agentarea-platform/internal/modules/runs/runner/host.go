package runner

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/coder/websocket"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	agentsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
	dataplanesapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
)

// HarnessPath is where a machine's host API takes the socket of one bound client's harness turns.
const HarnessPath = "/dataplane/v1/harness/clients/"

const (
	// reconcileEvery is how often the holder of a machine's socket reads the clients bound to it.
	reconcileEvery = 5 * time.Second
	minRedial      = time.Second
	maxRedial      = 30 * time.Second
)

// Host is the control plane's side of machines' harness role (ADR-0076): the process holding
// a machine's socket opens, through it, one runner socket per harness client bound to the
// machine, and serves each as the runner socket it is, with the client's turn worker and
// presence here. The machine never opens a stream.
type Host struct {
	d     *Deps
	every time.Duration
}

var _ dataplanesapi.Holder = (*Host)(nil)

// NewHost builds the host; d.Machines must read machines by id.
func NewHost(d Deps) *Host {
	d.defaults()
	return &Host{d: &d, every: reconcileEvery}
}

// Held runs the harness sockets of the machine until this process stops holding its socket.
func (h *Host) Held(ctx context.Context, m dataplanesapi.Held) {
	go h.run(ctx, m)
}

type stream struct {
	kind   string
	cancel context.CancelFunc
	done   chan struct{}
	// next is when a stream that ended may be dialed again, after backoff.
	next    time.Time
	backoff time.Duration
}

type streamEnded struct {
	clientID string
	opened   bool
}

func (h *Host) run(parent context.Context, m dataplanesapi.Held) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	log := h.d.Log.With("dataplane_id", m.MachineID, "workspace_id", m.WorkspaceID)
	streams := map[string]*stream{}
	ended := make(chan streamEnded)
	t := time.NewTicker(h.every)
	defer t.Stop()
	for {
		h.reconcile(ctx, log, m, streams, ended)
		select {
		case <-m.Done:
		case <-ctx.Done():
		case e := <-ended:
			h.onEnded(streams, e)
			continue
		case <-t.C:
			continue
		}
		break
	}
	cancel()
	// A stream's goroutine reports its end only while ctx lives, so none blocks here.
	for _, s := range streams {
		if s.done != nil {
			<-s.done
		}
	}
	log.Info("Machine harness sockets ended with its socket")
}

func (h *Host) onEnded(streams map[string]*stream, e streamEnded) {
	s, ok := streams[e.clientID]
	if !ok {
		return
	}
	s.done = nil
	if e.opened {
		s.backoff = minRedial
	} else {
		s.backoff = min(max(2*s.backoff, minRedial), maxRedial)
	}
	s.next = time.Now().Add(s.backoff)
}

// reconcile dials the bound clients the machine runs that have no socket, and closes the sockets
// of clients no longer bound.
func (h *Host) reconcile(ctx context.Context, log *slog.Logger, m dataplanesapi.Held, streams map[string]*stream, ended chan<- streamEnded) {
	want, err := h.wanted(ctx, m)
	if err != nil {
		log.Error("Could not read the harness clients bound to a machine; keeping its sockets as they are", "error", err.Error())
		return
	}
	for id, s := range streams {
		if c, ok := want[id]; !ok || c.Kind != s.kind {
			s.cancel()
			if s.done == nil {
				delete(streams, id)
			}
		}
	}
	slug := ""
	for id, c := range want {
		s := streams[id]
		if s != nil && (s.done != nil || time.Now().Before(s.next)) {
			continue
		}
		if slug == "" {
			if slug, err = h.d.Slugs.Slug(ctx, m.WorkspaceID); err != nil {
				log.Error("Could not read the workspace of a machine's harness clients", "error", err.Error())
				return
			}
		}
		ws, err := scope.NewWorkspace(m.WorkspaceID, slug)
		if err != nil {
			log.Error("A machine's workspace is not a workspace", "error", err.Error())
			return
		}
		sctx, cancel := context.WithCancel(ctx)
		if s == nil {
			s = &stream{}
			streams[id] = s
		}
		s.kind, s.cancel, s.done = c.Kind, cancel, make(chan struct{})
		go func(c agentsapi.RunnerClient, done chan struct{}) {
			defer close(done)
			opened := h.serveClient(sctx, log.With("client_id", c.ID), m, ws, c)
			cancel()
			select {
			case ended <- streamEnded{clientID: c.ID, opened: opened}:
			case <-ctx.Done():
			}
		}(c, s.done)
	}
}

// wanted are the harness clients bound to the machine whose kind it runs; none when the
// machine is revoked or no longer reports the harness role.
func (h *Host) wanted(ctx context.Context, m dataplanesapi.Held) (map[string]agentsapi.RunnerClient, error) {
	out := map[string]agentsapi.RunnerClient{}
	machine, found, err := h.d.Machines.Machine(ctx, m.WorkspaceID, m.MachineID)
	if err != nil || !found || machine.Revoked || !machine.Has(dataplanesapi.RoleHarness) {
		return out, err
	}
	ws, err := scope.NewWorkspace(m.WorkspaceID, "")
	if err != nil {
		return nil, err
	}
	bound, err := h.d.Clients.OnMachine(ctx, ws, m.MachineID)
	if err != nil {
		return nil, err
	}
	for _, c := range bound {
		if !c.Runner || !slices.Contains(machine.Harnesses, c.Kind) {
			continue
		}
		allowed, err := mayRunOn(ctx, h.d.Graph, c, m.MachineID)
		if err != nil {
			return nil, err
		}
		if allowed {
			out[c.ID] = c
		}
	}
	return out, nil
}

// mayRunOn is whether the client's turns run on machineID: it is bound there, and the graph
// lets whoever bound it have work run on the machine now.
func mayRunOn(ctx context.Context, g authz.Checker, c agentsapi.RunnerClient, machineID string) (bool, error) {
	if c.DataplaneID != machineID || c.DataplaneBoundBy == "" {
		return false, nil
	}
	return g.Check(ctx, c.DataplaneBoundBy, authz.CanRun, authz.TypeDataplane, machineID)
}

// serveClient dials the client's runner socket on the machine and serves it until it ends;
// opened reports whether the machine took the socket.
func (h *Host) serveClient(ctx context.Context, log *slog.Logger, m dataplanesapi.Held, ws scope.Workspace, c agentsapi.RunnerClient) (opened bool) {
	target := dataplanesapi.BaseURL(m.MachineID) + HarnessPath + url.PathEscape(c.ID) + "/connect?kind=" + url.QueryEscape(c.Kind)
	client := &http.Client{Transport: m.Transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	dctx, cancel := context.WithTimeout(ctx, helloTimeout)
	sock, res, err := websocket.Dial(dctx, target, &websocket.DialOptions{HTTPClient: client})
	cancel()
	if res != nil && res.Body != nil {
		_ = res.Body.Close()
	}
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			status := 0
			if res != nil {
				status = res.StatusCode
			}
			log.Warn("The machine did not take a harness client's socket", "status", status, "error", err.Error())
		}
		return false
	}
	log.Info("Opened a harness client's socket on its machine")
	newConn(h.d, sock, c, ws, m.MachineID).serve(ctx)
	return true
}
