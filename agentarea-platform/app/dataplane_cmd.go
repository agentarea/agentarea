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
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/config"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/dataplane"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/docker"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/tunnel"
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

// runDataplane is a workspace's own machine (ADR-0075). On its first start it
// trades the join token for a key of its own, kept in the state directory;
// then it holds a socket to the control plane and runs the MCP workloads the
// control plane opens over it, on docker or Kubernetes (AGENTAREA_MCP_BACKEND).
// It runs until stopped.
func (b *Build) runDataplane(ctx context.Context, args []string) (err error) {
	usage := fmt.Errorf("%w: dataplane --api url [--join token] [--name name] [--label k=v]... [--state-dir dir]", ErrUsage)
	fs := flag.NewFlagSet("dataplane", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	api := fs.String("api", "", "the control plane's API URL")
	join := fs.String("join", "", "the join token, needed on the first start only")
	name := fs.String("name", "", "the machine's name (default: the host name)")
	stateDir := fs.String("state-dir", dataplaneStateDir, "where the machine keeps its key")
	var labels stringList
	fs.Var(&labels, "label", "a label workspaces select machines by, key=value; repeatable")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 || *api == "" {
		return usage
	}
	apiURL, err := url.Parse(*api)
	if err != nil || (apiURL.Scheme != "https" && apiURL.Scheme != "http") || apiURL.Host == "" {
		return fmt.Errorf("%w: --api %q is not an http(s) URL", ErrUsage, *api)
	}
	parsed, err := domain.ParseLabels(labels)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUsage, err)
	}
	if *name == "" {
		if *name, err = os.Hostname(); err != nil {
			return fmt.Errorf("--name is not given and the host name is unknown: %w", err)
		}
	}
	l := config.New(b.lookup)
	backendKind, dc, kc := loadHostBackend(l)
	rb, err := b.bootstrap(ctx, l, "dataplane")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, rb.close()) }()
	log := rb.log
	st, err := tunnel.Enrol(ctx, tunnel.EnrolConfig{API: apiURL, StateDir: *stateDir, JoinToken: *join,
		Request: domain.JoinRequest{Name: *name, Labels: parsed, Version: buildVersion(), Backend: backendKind},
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
	host, err := dataplane.NewHost(dataplane.HostConfig{ID: st.ID, Token: token}, backend, log, nil)
	if err != nil {
		return err
	}
	log.InfoContext(ctx, "data plane connecting", "api", apiURL.Redacted(), "backend", backendKind)
	err = tunnel.Connect(ctx, tunnel.ConnectConfig{API: apiURL, Key: st.Key, Handler: host, Log: log,
		Hello: domain.Hello{Name: *name, Labels: parsed, Version: buildVersion(), Backend: backendKind, HostToken: token}})
	if ctx.Err() != nil {
		return nil
	}
	if errors.Is(err, domain.ErrKeyRefused) {
		return stopRevoked(err, backend, st.ID, log)
	}
	return err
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
