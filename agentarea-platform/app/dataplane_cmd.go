package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/config"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/dataplane"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/docker"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/kube"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
	dataplanesapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/tunnel"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/harness"
)

const (
	dataplaneStateDir = "/var/lib/agentarea/dataplane"
	dataplaneJoinWait = 30 * time.Second
	// dataplaneRevokeCleanup bounds removing a revoked machine's workloads.
	dataplaneRevokeCleanup = 2 * time.Minute
)

type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }

func (s *stringList) Set(v string) error {
	*s = append(*s, v)
	return nil
}

// runDataplane is a workspace's own machine (ADR-0075, ADR-0076). On its first
// start it trades a join token for a key of its own, kept in the state
// directory: the token comes from AGENTAREA_DATAPLANE_JOIN_TOKEN or --join-file,
// or --login mints one as the person signing in. Then it holds a socket to the
// control plane, over which it runs the MCP workloads the control plane opens
// (role mcp, on docker or Kubernetes per AGENTAREA_MCP_BACKEND) and the turns of
// the harness clients bound to it (role harness, the CLIs on this machine). It
// runs until stopped.
func (b *Build) runDataplane(ctx context.Context, args []string) (err error) {
	usage := fmt.Errorf("%w: dataplane --api url [--join-file path | --login [--workspace slug]] [--personal [--folders file]] [--insecure] [--name name] [--state-dir dir] "+
		"[--role mcp|harness]... [--harness kind]... [--harness-dir dir] [--login-from dir] [--allow-domain host]... [--allow-unsandboxed] [--capacity turns] [--acp-command cmd] [--pass-env NAME]...\n"+
		"       dataplane --setup-codex", ErrUsage)
	fs := flag.NewFlagSet("dataplane", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	api := fs.String("api", "", "the control plane's API URL")
	joinFile := fs.String("join-file", "", "a file holding the join token, needed on the first start only; or AGENTAREA_DATAPLANE_JOIN_TOKEN")
	login := fs.Bool("login", false, "join by signing in through the browser instead of with a join token")
	workspace := fs.String("workspace", "", "with --login: the slug of the workspace to join, when you are in several")
	personal := fs.Bool("personal", false, "the machine is your own computer: any member may join one, and it runs only your own harness turns")
	folders := fs.String("folders", "", "with --personal: a JSON file of your folders by key, for tasks that work in one")
	insecure := fs.Bool("insecure", false, "allow an http API URL on a host other than localhost")
	name := fs.String("name", "", "the machine's name (default: the host name)")
	stateDir := fs.String("state-dir", dataplaneStateDir, "where the machine keeps its key")
	harnessDir := fs.String("harness-dir", "", "where harness turns keep their task folders and profiles (default: ~/.agentarea/harness)")
	loginFrom := fs.String("login-from", "", "where the harness CLIs' logins are (default for codex: ~/.codex)")
	turnsAtOnce := fs.Int("capacity", 2, "turns one harness client runs at once")
	acpCommand := fs.String("acp-command", "", "the command of the custom acp harness")
	setupCodex := fs.Bool("setup-codex", false, "turn on Codex's managed network proxy on this machine, then exit")
	unsandboxed := fs.Bool("allow-unsandboxed", false, "run the turns of clients whose sandbox is off, with this machine's user's full access; "+
		"or AGENTAREA_DATAPLANE_ALLOW_UNSANDBOXED")
	var roles, harnesses, allowDomains, passEnv stringList
	fs.Var(&roles, "role", "what the machine does: mcp (host MCP workloads) or harness (run harness turns); repeatable, default mcp")
	fs.Var(&harnesses, "harness", "a harness CLI this machine runs: codex, claude, an ACP agent or acp; repeatable")
	fs.Var(&allowDomains, "allow-domain", "a host every sandboxed harness turn may reach; repeatable or comma-separated")
	fs.Var(&passEnv, "pass-env", "an env var an ACP harness keeps; repeatable or comma-separated")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return usage
	}
	if *setupCodex {
		written, err := harness.SetupCodexRequirements()
		if err != nil {
			return err
		}
		if written {
			_, err = fmt.Fprintln(os.Stderr, "Turned on Codex's managed network proxy")
		} else {
			_, err = fmt.Fprintln(os.Stderr, "Codex's managed network proxy is on already")
		}
		return err
	}
	if *api == "" || (*workspace != "" && !*login) {
		return usage
	}
	apiURL, err := dataplaneAPI(*api, *insecure)
	if err != nil {
		return err
	}
	hello := domain.Hello{Roles: roles, Harnesses: harnesses, Personal: *personal}
	if len(hello.Roles) == 0 {
		hello.Roles = []string{dataplanesapi.RoleMCP}
	}
	if err := hello.ValidateRoles(); err != nil {
		return fmt.Errorf("%w: %w", ErrUsage, err)
	}
	runsMCP, runsHarness := slices.Contains(hello.Roles, dataplanesapi.RoleMCP), slices.Contains(hello.Roles, dataplanesapi.RoleHarness)
	if runsHarness != (len(harnesses) > 0) {
		return fmt.Errorf("%w: the harness role and --harness go together", ErrUsage)
	}
	if (*personal && (runsMCP || !runsHarness)) || (*folders != "" && !*personal) {
		return fmt.Errorf("%w: --personal goes with --role harness alone, and --folders with --personal", ErrUsage)
	}
	if *name == "" {
		if *name, err = os.Hostname(); err != nil {
			return fmt.Errorf("--name is not given and the host name is unknown: %w", err)
		}
	}
	l := config.New(b.lookup)
	join, err := dataplaneJoinToken(l, *joinFile)
	if err != nil {
		return err
	}
	allowUnsandboxedTurns, err := allowUnsandboxed(l, *unsandboxed)
	if err != nil {
		return err
	}
	if allowUnsandboxedTurns && !runsHarness {
		return fmt.Errorf("%w: --allow-unsandboxed is for the harness role", ErrUsage)
	}
	if err := needsNoJail(harnesses, allowUnsandboxedTurns, *personal); err != nil {
		return err
	}
	if *login && join != "" {
		return fmt.Errorf("%w: --login mints its own join token; give no other", ErrUsage)
	}
	var backendKind string
	var dc docker.Config
	var kc kube.Config
	if runsMCP {
		backendKind, dc, kc = loadHostBackend(l)
	}
	rb, err := b.bootstrap(ctx, l, "dataplane")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, rb.close()) }()
	log := rb.log
	hc := &http.Client{Timeout: dataplaneJoinWait}
	if *login {
		if _, statErr := os.Stat(filepath.Join(*stateDir, tunnel.StateFile)); statErr == nil {
			return fmt.Errorf("%w: this machine has joined already (%s); --login joins a new one", ErrUsage, *stateDir)
		}
		join, err = machineLogin{API: apiURL, Workspace: *workspace, Name: *name, Personal: *personal, HTTP: hc, Ports: loginCallbackPorts(),
			Open: openBrowser(os.Stderr)}.joinToken(ctx)
		if err != nil {
			return err
		}
	}
	st, err := tunnel.Enrol(ctx, tunnel.EnrolConfig{API: apiURL, StateDir: *stateDir, JoinToken: join,
		Request: domain.JoinRequest{Name: *name, Version: buildVersion(), Backend: backendKind},
		HTTP:    hc})
	if err != nil {
		return err
	}
	log = log.With("dataplane_id", st.ID, "workspace_id", st.WorkspaceID)
	var backend workload.Backend
	if runsMCP {
		// The machine's workloads are not the platform's: no usage route, no
		// workload hooks, nothing metered.
		if backend, _, err = newHostBackend(ctx, backendKind, dc, kc, st.ID, log); err != nil {
			return err
		}
		if dk, ok := backend.(*docker.Backend); ok {
			if err := dk.CheckIsolation(ctx); err != nil {
				return err
			}
		}
	}
	var turns *harness.Machine
	if runsHarness {
		if turns, err = machineHarness(apiURL, st.Key, *stateDir, *harnessDir, *loginFrom, harnesses, allowDomains, passEnv, *turnsAtOnce, *acpCommand, allowUnsandboxedTurns, *personal, *folders, log); err != nil {
			return err
		}
		defer func() { err = errors.Join(err, turns.Close()) }()
		if err := turns.Start(ctx); err != nil {
			return err
		}
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return fmt.Errorf("host token: %w", err)
	}
	token := hex.EncodeToString(secret)
	var extra func(r httpx.Router) error
	if turns != nil {
		extra = func(r httpx.Router) error {
			r.Handle("GET /harness/clients/{client_id}/connect", http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				turns.Serve(w, req, req.PathValue("client_id"), req.URL.Query().Get("kind"))
			}))
			return nil
		}
	}
	hostConfig := dataplane.HostConfig{ID: st.ID, Token: token}
	hello.Name, hello.Version, hello.Backend, hello.HostToken = *name, buildVersion(), backendKind, token
	if backend != nil {
		hostConfig.Capacity = func(ctx context.Context) (dataplanesapi.Capacity, error) { return machineCapacity(ctx, backend) }
		if c, err := hostConfig.Capacity(ctx); err != nil {
			log.WarnContext(ctx, "this machine cannot read its memory; connections that run on any machine will not choose it", "error", err)
		} else {
			hello.Capacity = &c
		}
	}
	host, err := dataplane.NewHost(hostConfig, backend, log, extra)
	if err != nil {
		return err
	}
	log.InfoContext(ctx, "data plane connecting", "api", apiURL.Redacted(), "roles", hello.Roles, "harnesses", hello.Harnesses, "backend", backendKind)
	err = tunnel.Connect(ctx, tunnel.ConnectConfig{API: apiURL, Key: st.Key, Handler: host, Log: log, Hello: hello})
	if ctx.Err() != nil {
		return nil
	}
	if errors.Is(err, domain.ErrRevoked) && backend != nil {
		return stopRevoked(err, backend, st.ID, log)
	}
	return err
}

// machineHarness is the machine's harness role: the CLIs it runs turns of, in dir, with the
// machine's own state out of every turn's reach.
func machineHarness(api *url.URL, key, stateDir, dir, loginFrom string, kinds, allowDomains, passEnv []string, capacity int, acpCommand string,
	allowUnsandboxed, personal bool, folders string, log *slog.Logger) (*harness.Machine, error) {
	if dir == "" || (loginFrom == "" && slices.Contains(kinds, "codex")) {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("--harness-dir is not given and the home folder is unknown: %w", err)
		}
		if dir == "" {
			dir = filepath.Join(home, ".agentarea", "harness")
		}
		if loginFrom == "" {
			loginFrom = filepath.Join(home, ".codex")
		}
	}
	state, err := filepath.Abs(stateDir)
	if err != nil {
		return nil, err
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if root == state || strings.HasPrefix(root, state+string(filepath.Separator)) {
		return nil, fmt.Errorf("%w: --harness-dir %s is inside --state-dir, which holds the machine's key and no turn may read", ErrUsage, root)
	}
	hidden := []string{state}
	if folders != "" {
		if folders, err = filepath.Abs(folders); err != nil {
			return nil, err
		}
		hidden = append(hidden, folders)
	}
	return harness.New(harness.Config{API: api, Key: key, Root: root, LoginFrom: loginFrom, Hidden: hidden,
		AllowDomains: splitList(allowDomains), Capacity: capacity, Harnesses: kinds, ACPCommand: strings.Fields(acpCommand),
		PassEnv: splitList(passEnv), AllowUnsandboxed: allowUnsandboxed, Personal: personal, Folders: folders, Log: log.With("component", "harness")})
}

// needsNoJail refuses a machine that would fail every turn of one of its harnesses.
func needsNoJail(kinds []string, allowUnsandboxed, personal bool) error {
	for _, kind := range kinds {
		if !allowUnsandboxed && !harness.HasJail(kind) && (!personal || !harness.RunsOnPersonal(kind)) {
			return fmt.Errorf("%w: %s has no command sandbox, so what it runs may do whatever this machine's user may; start with --allow-unsandboxed to accept that", ErrUsage, kind)
		}
	}
	return nil
}

func splitList(values []string) []string {
	var out []string
	for _, v := range values {
		for _, part := range strings.Split(v, ",") {
			if part = strings.TrimSpace(part); part != "" {
				out = append(out, part)
			}
		}
	}
	return out
}

// machineCapacity is this machine's memory, as Linux reports it, its CPUs,
// and the memory limit of a workload that sets none.
func machineCapacity(ctx context.Context, backend workload.Backend) (dataplanesapi.Capacity, error) {
	f, err := os.Open(dataplane.MemInfoPath)
	if err != nil {
		return dataplanesapi.Capacity{}, fmt.Errorf("read the machine's memory: %w", err)
	}
	defer func() { _ = f.Close() }()
	return dataplane.HostCapacity(ctx, f, runtime.NumCPU(), backend)
}

// dataplaneAPI is the control plane's URL. The machine's key, its workloads'
// secrets and its registry passwords travel over it, so it is https unless it
// is this host or the operator says otherwise.
func dataplaneAPI(raw string, insecure bool) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" {
		return nil, fmt.Errorf("%w: --api %q is not an http(s) URL", ErrUsage, raw)
	}
	if u.Scheme == "http" && !insecure && !isLoopback(u.Hostname()) {
		return nil, fmt.Errorf("%w: --api %s would carry the machine's key in cleartext; use https, or --insecure on a network you trust", ErrUsage, u.Redacted())
	}
	return u, nil
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// dataplaneJoinToken is the join token from AGENTAREA_DATAPLANE_JOIN_TOKEN or
// the file --join-file names, never the command line; empty when neither,
// which a machine that already joined does not need.
func dataplaneJoinToken(l *config.Loader, file string) (string, error) {
	env, _ := l.OptionalEnv("AGENTAREA_DATAPLANE_JOIN_TOKEN")
	switch {
	case env != "" && file != "":
		return "", fmt.Errorf("%w: give the join token in AGENTAREA_DATAPLANE_JOIN_TOKEN or --join-file, not both", ErrUsage)
	case file != "":
		raw, err := os.ReadFile(file)
		if err != nil {
			return "", fmt.Errorf("read the join token: %w", err)
		}
		return strings.TrimSpace(string(raw)), nil
	}
	return env, nil
}

// allowUnsandboxed is whether the machine runs the turns of clients whose sandbox is off:
// --allow-unsandboxed or AGENTAREA_DATAPLANE_ALLOW_UNSANDBOXED; off by default.
func allowUnsandboxed(l *config.Loader, flag bool) (bool, error) {
	env := l.BoolEnv("AGENTAREA_DATAPLANE_ALLOW_UNSANDBOXED", false)
	if err := l.Err(); err != nil {
		return false, err
	}
	return flag || env, nil
}

// stopRevoked removes every workload a revoked machine created, then fails:
// nothing of the workspace keeps running on it, and its supervisor sees it.
func stopRevoked(cause error, backend workload.Backend, id string, log *slog.Logger) error {
	ctx, cancel := context.WithTimeout(context.Background(), dataplaneRevokeCleanup)
	defer cancel()
	log.ErrorContext(ctx, "data plane revoked; removing its workloads", "cause", cause.Error())
	removed, err := dataplane.RemoveOwned(ctx, backend, id, log)
	log.InfoContext(ctx, "data plane revoked; workloads removed", "count", len(removed), "instances", removed)
	if err != nil {
		return fmt.Errorf("%w; removing its workloads: %w", cause, err)
	}
	return fmt.Errorf("%w; removed %d workloads", cause, len(removed))
}
