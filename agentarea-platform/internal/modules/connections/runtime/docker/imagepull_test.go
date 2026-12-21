package docker

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
)

// registry is a host whose image is absent until a pull finishes; a pull
// waits for release.
type registry struct {
	present atomic.Bool
	pulls   atomic.Int32
	release chan struct{}
	refuse  bool
}

func (g *registry) runner(t *testing.T) *fakeRunner {
	return freshHost(t, func(args []string) (reply, bool) {
		switch {
		case args[0] == "image" && args[1] == "inspect":
			if g.present.Load() {
				return reply{stdout: "sha256:1\n"}, true
			}
			return reply{stderr: "Error response from daemon: No such image: vendor/mcp:1.0", err: exitErr()}, true
		case args[0] == "pull":
			g.pulls.Add(1)
			if g.release != nil {
				<-g.release
			}
			if g.refuse {
				return reply{stderr: "Error response from daemon: Head \"https://ghcr.io/v2/x/manifests/1\": unauthorized", err: exitErr()}, true
			}
			g.present.Store(true)
			return reply{}, true
		}
		return reply{}, false
	})
}

func TestAnAbsentImageIsPulledBeforeTheRun(t *testing.T) {
	g := &registry{}
	r := g.runner(t)
	b, _ := newTestBackend(t, testConfig(), r)
	if _, err := b.Create(context.Background(), spec("i-1")); err != nil {
		t.Fatal(err)
	}
	calls := r.joined()
	if g.pulls.Load() != 1 || strings.Index(calls, "pull") > strings.Index(calls, "run -d") {
		t.Fatalf("want one pull before the run:\n%s", calls)
	}
}

func TestAPresentImageIsNotPulled(t *testing.T) {
	g := &registry{}
	g.present.Store(true)
	b, _ := newTestBackend(t, testConfig(), g.runner(t))
	if _, err := b.Create(context.Background(), spec("i-1")); err != nil {
		t.Fatal(err)
	}
	if g.pulls.Load() != 0 {
		t.Fatal("a present image was pulled")
	}
}

// A start whose caller gives up does not cut the pull: it finishes, and the
// next start runs the image without pulling it again.
func TestAPullOutlivesTheStartThatAskedForIt(t *testing.T) {
	g := &registry{release: make(chan struct{})}
	r := g.runner(t)
	b, _ := newTestBackend(t, testConfig(), r)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := b.Create(ctx, spec("i-1"))
	if err == nil || !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "still being pulled") {
		t.Fatalf("err = %v, want the pull still running past the caller's deadline", err)
	}
	if r.called("run -d") {
		t.Fatal("ran before the image was there")
	}
	close(g.release)
	deadline := time.Now().Add(2 * time.Second)
	for !g.present.Load() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !g.present.Load() {
		t.Fatal("the pull did not finish after its caller left")
	}
	if _, err := b.Create(context.Background(), spec("i-1")); err != nil {
		t.Fatal(err)
	}
	if g.pulls.Load() != 1 {
		t.Fatalf("pulls = %d, want the one that outlived its caller", g.pulls.Load())
	}
}

func TestConcurrentStartsOfOneImageShareOnePull(t *testing.T) {
	g := &registry{release: make(chan struct{})}
	b, _ := newTestBackend(t, testConfig(), g.runner(t))
	var wg sync.WaitGroup
	errs := make(chan error, 3)
	for _, id := range []string{"i-1", "i-2", "i-3"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := b.Create(context.Background(), spec(id))
			errs <- err
		}()
	}
	time.Sleep(50 * time.Millisecond)
	close(g.release)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if g.pulls.Load() != 1 {
		t.Fatalf("pulls = %d, want one shared pull", g.pulls.Load())
	}
}

func TestARefusedPullIsAPullRefusalAndIsTriedAgainNextTime(t *testing.T) {
	g := &registry{refuse: true}
	b, _ := newTestBackend(t, testConfig(), g.runner(t))
	_, err := b.Create(context.Background(), spec("i-1"))
	var refused *workload.PullRefusedError
	if !errors.As(err, &refused) || refused.Image != "vendor/mcp:1.0" {
		t.Fatalf("err = %v, want a pull refusal", err)
	}
	_, _ = b.Create(context.Background(), spec("i-1"))
	if g.pulls.Load() != 2 {
		t.Fatalf("pulls = %d, want a failed pull not remembered", g.pulls.Load())
	}
}
