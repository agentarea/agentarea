package docker

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
	dataplanesapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
)

// pullTimeout bounds one image pull, which runs apart from the start that
// asked for it.
const pullTimeout = 30 * time.Minute

// pulls are the image pulls this host is running. A pull outlives the start
// that asked for it: the first start of a large image on a fresh machine takes
// longer than its caller waits, and a pull cut short starts over. A start of
// an image already being pulled waits for that pull.
type pulls struct {
	mu      sync.Mutex
	running map[string]*pull
}

type pull struct {
	done chan struct{}
	err  error
}

// ensureImage has the image on the host before the run: a pull with the
// workspace's credential always (it proves the credential), otherwise one only
// when the image is absent.
func (b *Backend) ensureImage(ctx context.Context, image string, auth *dataplanesapi.RegistryAuth) error {
	key := image
	if auth != nil {
		key += "\x00" + auth.Registry + "\x00" + auth.Username
	} else if _, _, err := b.run.Run(ctx, "image", "inspect", "--format", "{{.Id}}", image); err == nil {
		return nil
	}
	p := b.startPull(ctx, key, func(ctx context.Context) error {
		if auth != nil {
			return b.pullWithAuth(ctx, image, *auth)
		}
		return b.pullPublic(ctx, image)
	})
	select {
	case <-p.done:
		return p.err
	case <-ctx.Done():
		return fmt.Errorf("image %s is still being pulled; a later start uses it: %w", image, ctx.Err())
	}
}

func (b *Backend) startPull(ctx context.Context, key string, fn func(context.Context) error) *pull {
	b.pulls.mu.Lock()
	defer b.pulls.mu.Unlock()
	if p, ok := b.pulls.running[key]; ok {
		return p
	}
	if b.pulls.running == nil {
		b.pulls.running = map[string]*pull{}
	}
	p := &pull{done: make(chan struct{})}
	b.pulls.running[key] = p
	pullCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), pullTimeout)
	go func() {
		defer cancel()
		p.err = fn(pullCtx)
		b.pulls.mu.Lock()
		delete(b.pulls.running, key)
		b.pulls.mu.Unlock()
		close(p.done)
	}()
	return p
}

// pullPublic pulls an image the host's own runtime may fetch.
func (b *Backend) pullPublic(ctx context.Context, image string) error {
	began := time.Now()
	_, stderr, err := b.run.Run(ctx, "pull", "--quiet", image)
	if err != nil {
		b.log.ErrorContext(ctx, "the container runtime could not pull the MCP image",
			"image", image, "error", err, "output", strings.TrimSpace(string(stderr)))
		if workload.PullRefusal(string(stderr)) {
			return &workload.PullRefusedError{Registry: dataplanesapi.RegistryHost(image), Image: image}
		}
		return fmt.Errorf("pulling %s failed: %s", image, runtimeRefusal(stderr))
	}
	b.log.InfoContext(ctx, "MCP image pulled", "image", image, "took", time.Since(began).Round(time.Second).String())
	return nil
}
