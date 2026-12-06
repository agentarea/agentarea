package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
)

func TestReadingALiveFileDoesNotStartASandbox(t *testing.T) {
	var ensure []string
	status := http.StatusOK
	m := &manager{handler: func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path != "/sandbox/file-content" || r.URL.Query().Get("path") != "outputs/a.json" {
			return false
		}
		ensure = append(ensure, r.URL.Query().Get("ensure"))
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"a":1}`)
		return true
	}}
	f, _ := runtimeFixture(t, m)
	ctx, rt := context.Background(), f.svc.Runtime()

	data, live, err := rt.ReadLiveFile(ctx, wsID, taskID, "outputs/a.json")
	if err != nil || !live || string(data) != `{"a":1}` {
		t.Fatalf("live read = %q %v %v", data, live, err)
	}
	status = http.StatusGone
	if data, live, err = rt.ReadLiveFile(ctx, wsID, taskID, "outputs/a.json"); err != nil || live || data != nil {
		t.Fatalf("no sandbox = %q %v %v", data, live, err)
	}
	status = http.StatusNotFound
	if _, live, err = rt.ReadLiveFile(ctx, wsID, taskID, "outputs/a.json"); !errors.Is(err, api.ErrFileNotFound) || !live {
		t.Fatalf("missing file = %v %v", live, err)
	}
	if want := []string{"false", "false", "false"}; !slices.Equal(ensure, want) {
		t.Fatalf("ensure = %q, want %q", ensure, want)
	}
}
