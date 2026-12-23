package docker

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
)

// TestFilesSurviveARealContainer runs against the local Docker daemon with an
// image it already has, named by AGENTAREA_DOCKER_TEST_IMAGE (needs sh).
func TestFilesSurviveARealContainer(t *testing.T) {
	image := os.Getenv("AGENTAREA_DOCKER_TEST_IMAGE")
	if image == "" {
		t.Skip("AGENTAREA_DOCKER_TEST_IMAGE is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cfg := testConfig()
	cfg.Network, cfg.NamePrefix, cfg.MaxContainers = "bridge", "aa-state-test-", 1000
	b, err := New(cfg, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	var in bytes.Buffer
	w := tar.NewWriter(&in)
	if err := errors.Join(w.WriteHeader(&tar.Header{Name: "launch.json", Typeflag: tar.TypeReg, Size: 6, Mode: 0o666}),
		func() error { _, err := w.Write([]byte("pushed")); return err }(), w.Close()); err != nil {
		t.Fatal(err)
	}
	id := uuid.NewString()
	spec := workload.Spec{InstanceID: id, ServiceName: id, Image: image, Port: 8000, StatePath: "/tmp/state", WritablePaths: []string{"/run"},
		Entrypoint: []string{"sh", "-c", "echo -n ' and changed' >> /tmp/state/launch.json; exec sleep 300"}}
	if _, err := b.Create(ctx, spec); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := b.Delete(context.Background(), id); err != nil {
			t.Error(err)
		}
	})
	if err := b.Restore(ctx, id, in.Bytes()); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	running, err := b.Peek(ctx, id)
	if err != nil || !bytes.Contains(running, []byte("pushed and changed")) {
		t.Errorf("a running server's files: %v", err)
	}
	if st, err := b.Status(ctx, id); err != nil || st.Status != "running" {
		t.Errorf("reading its files stopped the server: %+v, %v", st, err)
	}
	raw, err := b.Save(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	files, err := workload.NormalizeState(raw, "state")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(files, []byte("pushed and changed")) {
		t.Error("the server's change is not in its saved files")
	}
	vols, err := exec.CommandContext(ctx, "docker", "inspect", "-f", "{{range .Mounts}}{{.Name}} {{end}}", cfg.ContainerName(id)).Output()
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Delete(ctx, id); err != nil {
		t.Fatal(err)
	}
	for _, v := range strings.Fields(string(vols)) {
		if exec.CommandContext(ctx, "docker", "volume", "inspect", v).Run() == nil {
			t.Errorf("volume %s outlived its container", v)
		}
	}
}
