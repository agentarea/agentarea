package dataplane

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
	dataplanesapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
)

type refusingBackend struct{ fakeBackend }

func (*refusingBackend) Create(_ context.Context, spec workload.Spec) (workload.Status, error) {
	return workload.Status{}, &workload.PullRefusedError{Registry: "ghcr.io", Image: spec.Image, Authenticated: spec.PullAuth != nil}
}

func TestAPullCredentialCrossesTheWireAndIsNeverLogged(t *testing.T) {
	var logs bytes.Buffer
	b := &fakeBackend{instances: map[string]workload.Status{}}
	h, err := NewHost(HostConfig{ID: "agent-1", Token: testToken, Addr: ":0"}, b, slog.New(slog.NewJSONHandler(&logs, nil)), nil)
	if err != nil {
		t.Fatal(err)
	}
	c := testClient(t, h)
	auth := &dataplanesapi.RegistryAuth{Registry: "ghcr.io", Username: "bot", Password: "s3cret-token"}
	if _, err := c.Create(context.Background(), workload.Spec{InstanceID: "i-1", Name: "i-1", ServiceName: "i-1",
		Image: "ghcr.io/acme/server:1", Port: 8080, PullAuth: auth}); err != nil {
		t.Fatal(err)
	}
	if b.created == nil || b.created.PullAuth == nil || *b.created.PullAuth != *auth {
		t.Fatalf("the backend got %+v", b.created)
	}
	if strings.Contains(logs.String(), "s3cret-token") {
		t.Fatalf("the host logged the credential: %s", logs.String())
	}
}

func TestARefusedPullReachesTheControlPlaneNamingTheRegistry(t *testing.T) {
	c := testClient(t, newTestHost(t, &refusingBackend{}, nil))
	_, err := c.Create(context.Background(), workload.Spec{InstanceID: "i-1", Name: "i-1", ServiceName: "i-1",
		Image: "ghcr.io/acme/server:1", Port: 8080, PullAuth: &dataplanesapi.RegistryAuth{Registry: "ghcr.io", Username: "bot", Password: "x"}})
	var reason interface{ FailureReason() string }
	if !errors.As(err, &reason) || !strings.Contains(reason.FailureReason(), "ghcr.io") || !strings.Contains(reason.FailureReason(), "credential") {
		t.Fatalf("create failed with %v", err)
	}
}

type fullBackend struct{ refusingBackend }

func (*fullBackend) Create(context.Context, workload.Spec) (workload.Status, error) {
	return workload.Status{}, &workload.NoRoomError{Limit: 50}
}

func TestAFullMachineTellsTheControlPlaneItIsOnlyFull(t *testing.T) {
	spec := workload.Spec{InstanceID: "i-1", Name: "i-1", ServiceName: "i-1", Image: "ghcr.io/acme/server:1", Port: 8080}
	for want, c := range map[bool]*Client{
		true:  testClient(t, newTestHost(t, &fullBackend{}, nil)),
		false: testClient(t, newTestHost(t, &refusingBackend{}, nil)),
	} {
		_, err := c.Create(context.Background(), spec)
		full, ok := errors.AsType[interface {
			error
			NoCapacity() bool
		}](err)
		if !ok || full.NoCapacity() != want {
			t.Errorf("no capacity = %v, want %v: %v", ok && full.NoCapacity(), want, err)
		}
	}
}
