package app

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/config"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/domain"
)

type machineWorkloads struct {
	running map[string][]string
	deleted []string
}

func (m *machineWorkloads) Create(context.Context, workload.Spec) (workload.Status, error) {
	return workload.Status{}, errors.New("a revoked machine starts nothing")
}

func (m *machineWorkloads) Delete(_ context.Context, id string) error {
	m.deleted = append(m.deleted, id)
	return nil
}

func (m *machineWorkloads) Status(context.Context, string) (workload.Status, error) {
	return workload.Status{}, workload.ErrNotFound
}

func (m *machineWorkloads) Reservation(context.Context) (workload.Reservation, error) {
	return workload.Reservation{}, nil
}

func (m *machineWorkloads) Instances(_ context.Context, _, owner string) ([]string, error) {
	return m.running[owner], nil
}

func TestARevokedMachineRemovesItsWorkloadsAndFails(t *testing.T) {
	b := &machineWorkloads{running: map[string][]string{"dp-1": {"i-1", "i-2"}, "dp-2": {"not-mine"}}}
	err := stopRevoked(domain.ErrRevoked, b, "dp-1", slog.New(slog.DiscardHandler))
	if !errors.Is(err, domain.ErrRevoked) || !slices.Equal(b.deleted, []string{"i-1", "i-2"}) {
		t.Fatalf("err %v deleted %v", err, b.deleted)
	}
}

func TestAMachineSpeaksToTheControlPlaneOverTLSOnly(t *testing.T) {
	for _, c := range []struct {
		api      string
		insecure bool
		ok       bool
	}{
		{"https://api.example.com", false, true},
		{"http://api.example.com", false, false},
		{"http://api.example.com", true, true},
		{"http://localhost:8000", false, true},
		{"http://127.0.0.1:8000", false, true},
		{"http://[::1]:8000", false, true},
		{"ftp://api.example.com", true, false},
		{"https://", false, false},
	} {
		_, err := dataplaneAPI(c.api, c.insecure)
		if (err == nil) != c.ok {
			t.Errorf("%s insecure=%v: %v", c.api, c.insecure, err)
		}
	}
}

func TestTheJoinTokenComesFromTheEnvironmentOrAFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "join")
	if err := os.WriteFile(file, []byte("aadpj_from-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := func(v string) *config.Loader {
		return config.New(func(k string) (string, bool) {
			if k == "AGENTAREA_DATAPLANE_JOIN_TOKEN" && v != "" {
				return v, true
			}
			return "", false
		})
	}
	if tok, err := dataplaneJoinToken(env("aadpj_from-env"), ""); err != nil || tok != "aadpj_from-env" {
		t.Fatalf("env: %q %v", tok, err)
	}
	if tok, err := dataplaneJoinToken(env(""), file); err != nil || tok != "aadpj_from-file" {
		t.Fatalf("file: %q %v", tok, err)
	}
	if tok, err := dataplaneJoinToken(env(""), ""); err != nil || tok != "" {
		t.Fatalf("none: %q %v", tok, err)
	}
	if _, err := dataplaneJoinToken(env("aadpj_from-env"), file); !errors.Is(err, ErrUsage) {
		t.Fatalf("two sources were accepted: %v", err)
	}
	if _, err := dataplaneJoinToken(env(""), filepath.Join(dir, "missing")); err == nil {
		t.Fatal("a missing file was accepted")
	}
}

func TestUnsandboxedTurnsAreAllowedByTheFlagOrTheEnvironment(t *testing.T) {
	env := func(v string) *config.Loader {
		return config.New(func(k string) (string, bool) {
			if k == "AGENTAREA_DATAPLANE_ALLOW_UNSANDBOXED" && v != "" {
				return v, true
			}
			return "", false
		})
	}
	for _, c := range []struct {
		flag  bool
		env   string
		allow bool
	}{{false, "", false}, {true, "", true}, {false, "true", true}, {false, "false", false}} {
		if got, err := allowUnsandboxed(env(c.env), c.flag); err != nil || got != c.allow {
			t.Errorf("flag %v env %q: %v %v", c.flag, c.env, got, err)
		}
	}
	if _, err := allowUnsandboxed(env("maybe"), false); err == nil {
		t.Fatal("an unreadable value was taken for false")
	}
}

func TestOnAPersonalMachineClaudeNeedsNoJailAndOthersStillDo(t *testing.T) {
	if err := needsNoJail([]string{"codex", "claude"}, false, true); err != nil {
		t.Fatal(err)
	}
	if err := needsNoJail([]string{"opencode"}, false, true); !errors.Is(err, ErrUsage) {
		t.Fatalf("opencode: %v", err)
	}
}

func TestAHarnessWithoutACommandJailNeedsTheMachinesConsent(t *testing.T) {
	if err := errors.Join(needsNoJail([]string{"codex"}, false, false), needsNoJail([]string{"codex", "claude", "opencode"}, true, false)); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"claude", "acp", "opencode"} {
		if err := needsNoJail([]string{"codex", kind}, false, false); !errors.Is(err, ErrUsage) || !strings.Contains(err.Error(), "--allow-unsandboxed") {
			t.Errorf("%s: %v", kind, err)
		}
	}
}
