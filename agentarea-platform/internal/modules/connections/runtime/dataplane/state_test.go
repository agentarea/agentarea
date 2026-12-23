package dataplane

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
)

type plainBackend struct{ workload.Backend }

func (plainBackend) Status(context.Context, string) (workload.Status, error) {
	return workload.Status{Status: "running", Labels: map[string]string{OwnerLabel: "dp"}}, nil
}

type filesBackend struct {
	plainBackend
	state []byte
	err   error
}

func (b *filesBackend) Restore(_ context.Context, _ string, state []byte) error {
	b.state = state
	return b.err
}

func (b *filesBackend) Peek(context.Context, string) ([]byte, error) { return b.state, b.err }

func (b *filesBackend) Save(context.Context, string) ([]byte, error) { return b.state, b.err }

func dial(t *testing.T, b workload.Backend) *Client {
	t.Helper()
	token := strings.Repeat("t", minTokenLength)
	h, err := NewHost(HostConfig{ID: "dp", Token: token}, b, slog.New(slog.DiscardHandler), nil)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c, err := NewClient(ClientConfig{BaseURL: srv.URL, Token: token}, http.DefaultTransport)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestFilesCrossTheMachineProtocol(t *testing.T) {
	ctx := context.Background()
	c := dial(t, &filesBackend{})
	if err := c.Restore(ctx, "i1", []byte("tar")); err != nil {
		t.Fatal(err)
	}
	if got, err := c.Save(ctx, "i1"); err != nil || string(got) != "tar" {
		t.Errorf("save = %q, %v", got, err)
	}
	if got, err := c.Peek(ctx, "i1"); err != nil || string(got) != "tar" {
		t.Errorf("peek = %q, %v", got, err)
	}
}

func TestFilesTheMachineCannotSendAreARefusalNotAnOutage(t *testing.T) {
	var refused *workload.StateError
	_, err := dial(t, &filesBackend{err: &workload.StateError{Reason: "larger than 40 MiB"}}).Save(context.Background(), "i1")
	if !errors.As(err, &refused) || refused.Reason != "larger than 40 MiB" {
		t.Errorf("err = %v", err)
	}
}

// An agent from before Peek has the path for PUT only.
func TestAnAgentTooOldToReadARunningServersFilesSaysSo(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("PUT "+instancesPrefix+"{id}/state", func(http.ResponseWriter, *http.Request) {})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c, err := NewClient(ClientConfig{BaseURL: srv.URL, Token: strings.Repeat("t", minTokenLength)}, http.DefaultTransport)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Peek(context.Background(), "i1"); !errors.Is(err, workload.ErrStateUnsupported) {
		t.Errorf("err = %v", err)
	}
}

func TestAnAgentThatKeepsNoFilesSaysSo(t *testing.T) {
	if err := dial(t, plainBackend{}).Restore(context.Background(), "i1", nil); !errors.Is(err, workload.ErrStateUnsupported) {
		t.Errorf("err = %v", err)
	}
}
