package docker

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/runtime/workload"
)

// stopGrace is how long a server gets to write its files before it is killed.
const stopGrace = "10"

// maxArchive leaves room for tar's own blocks around the largest state.
const maxArchive = workload.MaxStateBytes + 32<<20

// piper is a Runner that streams a command's input and output.
type piper interface {
	Pipe(ctx context.Context, stdin io.Reader, stdout io.Writer, args ...string) (stderr []byte, err error)
}

var _ workload.Stateful = (*Backend)(nil)

func (b *Backend) pipe(ctx context.Context, stdin io.Reader, stdout io.Writer, args ...string) ([]byte, error) {
	p, ok := b.run.(piper)
	if !ok {
		return nil, workload.ErrStateUnsupported
	}
	return p.Pipe(ctx, stdin, stdout, args...)
}

// stateful finds the instance's container and the directory it keeps, "" for
// one created without any.
func (b *Backend) stateful(ctx context.Context, instanceID string) (name, dir string, info inspected, err error) {
	name = b.cfg.ContainerName(instanceID)
	if info, err = b.inspect(ctx, name); err != nil {
		return "", "", inspected{}, err
	}
	if err = info.ownedBy(instanceID); err != nil {
		return "", "", inspected{}, err
	}
	return name, info.Config.Labels[workload.StatePathLabel], info, nil
}

// Restore puts state into the created container's volume and starts it.
func (b *Backend) Restore(ctx context.Context, instanceID string, state []byte) error {
	name, dir, info, err := b.stateful(ctx, instanceID)
	if err != nil {
		return err
	}
	if dir == "" {
		return fmt.Errorf("container %s keeps no files", name)
	}
	if info.State.Running {
		return fmt.Errorf("container %s already runs; its files are not replaced under it", name)
	}
	if len(state) > 0 {
		if stderr, err := b.pipe(ctx, bytes.NewReader(state), io.Discard, "cp", "-", name+":"+dir); err != nil {
			return fmt.Errorf("putting files into container %s: %w: %s", name, err, strings.TrimSpace(string(stderr)))
		}
	}
	if _, stderr, err := b.run.Run(ctx, "start", name); err != nil {
		return fmt.Errorf("starting container %s: %w: %s", name, err, strings.TrimSpace(string(stderr)))
	}
	return nil
}

// Save stops the container and archives the directory it keeps.
func (b *Backend) Save(ctx context.Context, instanceID string) ([]byte, error) {
	name, dir, info, err := b.stateful(ctx, instanceID)
	if err != nil {
		return nil, err
	}
	if dir == "" {
		return nil, nil
	}
	if info.State.Running {
		if _, stderr, err := b.run.Run(ctx, "stop", "-t", stopGrace, name); err != nil {
			return nil, fmt.Errorf("stopping container %s: %w: %s", name, err, strings.TrimSpace(string(stderr)))
		}
	}
	return b.archive(ctx, name, dir)
}

// Peek archives the directory the container keeps and leaves it running.
func (b *Backend) Peek(ctx context.Context, instanceID string) ([]byte, error) {
	name, dir, _, err := b.stateful(ctx, instanceID)
	if err != nil || dir == "" {
		return nil, err
	}
	return b.archive(ctx, name, dir)
}

func (b *Backend) archive(ctx context.Context, name, dir string) ([]byte, error) {
	out := &capped{max: maxArchive}
	if stderr, err := b.pipe(ctx, nil, out, "cp", name+":"+dir, "-"); err != nil {
		if out.over {
			return nil, &workload.StateError{Reason: fmt.Sprintf("larger than %d MiB", workload.MaxStateBytes>>20)}
		}
		return nil, fmt.Errorf("reading files of container %s: %w: %s", name, err, strings.TrimSpace(string(stderr)))
	}
	return out.Bytes(), nil
}

var errOver = errors.New("archive over its limit")

type capped struct {
	bytes.Buffer
	max  int
	over bool
}

func (c *capped) Write(p []byte) (int, error) {
	if c.Len()+len(p) > c.max {
		c.over = true
		return 0, errOver
	}
	return c.Buffer.Write(p)
}
