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
	"runtime"
	"strings"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/config"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/dataplane"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/docker"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
	dataplanesapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/tunnel"
)

const (
	dataplaneStateDir = "/var/lib/agentarea/dataplane"
	dataplaneJoinWait = 30 * time.Second
	// dataplaneRevokeCleanup bounds removing a revoked machine's workloads.
	dataplaneRevokeCleanup = 2 * time.Minute
)

// runDataplane is a workspace's own machine (ADR-0075). On its first start it
// trades the join token for a key of its own, kept in the state directory;
// then it holds a socket to the control plane and runs the MCP workloads the
// control plane opens over it, on docker or Kubernetes (AGENTAREA_MCP_BACKEND).
// It runs until stopped.
func (b *Build) runDataplane(ctx context.Context, args []string) (err error) {
	usage := fmt.Errorf("%w: dataplane --api url [--join-file path] [--insecure] [--name name] [--state-dir dir]", ErrUsage)
	fs := flag.NewFlagSet("dataplane", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	api := fs.String("api", "", "the control plane's API URL")
	joinFile := fs.String("join-file", "", "a file holding the join token, needed on the first start only; or AGENTAREA_DATAPLANE_JOIN_TOKEN")
	insecure := fs.Bool("insecure", false, "allow an http API URL on a host other than localhost")
	name := fs.String("name", "", "the machine's name (default: the host name)")
	stateDir := fs.String("state-dir", dataplaneStateDir, "where the machine keeps its key")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 || *api == "" {
		return usage
	}
	apiURL, err := dataplaneAPI(*api, *insecure)
	if err != nil {
		return err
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
	backendKind, dc, kc := loadHostBackend(l)
	rb, err := b.bootstrap(ctx, l, "dataplane")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, rb.close()) }()
	log := rb.log
	st, err := tunnel.Enrol(ctx, tunnel.EnrolConfig{API: apiURL, StateDir: *stateDir, JoinToken: join,
		Request: domain.JoinRequest{Name: *name, Version: buildVersion(), Backend: backendKind},
		HTTP:    &http.Client{Timeout: dataplaneJoinWait}})
	if err != nil {
		return err
	}
	log = log.With("dataplane_id", st.ID, "workspace_id", st.WorkspaceID)
	// The machine's workloads are not the platform's: no usage route, no
	// workload hooks, nothing metered.
	backend, _, err := newHostBackend(ctx, backendKind, dc, kc, st.ID, log)
	if err != nil {
		return err
	}
	if dk, ok := backend.(*docker.Backend); ok {
		if err := dk.CheckIsolation(ctx); err != nil {
			return err
		}
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return fmt.Errorf("host token: %w", err)
	}
	token := hex.EncodeToString(secret)
	capacity := func(ctx context.Context) (dataplanesapi.Capacity, error) { return machineCapacity(ctx, backend) }
	host, err := dataplane.NewHost(dataplane.HostConfig{ID: st.ID, Token: token, Capacity: capacity}, backend, log, nil)
	if err != nil {
		return err
	}
	hello := domain.Hello{Name: *name, Version: buildVersion(), Backend: backendKind, HostToken: token}
	if c, err := capacity(ctx); err != nil {
		log.WarnContext(ctx, "this machine cannot read its memory; connections that run on any machine will not choose it", "error", err)
	} else {
		hello.Capacity = &c
	}
	log.InfoContext(ctx, "data plane connecting", "api", apiURL.Redacted(), "backend", backendKind)
	err = tunnel.Connect(ctx, tunnel.ConnectConfig{API: apiURL, Key: st.Key, Handler: host, Log: log, Hello: hello})
	if ctx.Err() != nil {
		return nil
	}
	if errors.Is(err, domain.ErrRevoked) {
		return stopRevoked(err, backend, st.ID, log)
	}
	return err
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
