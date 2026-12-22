package workload

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
)

// MaxStateBytes bounds the files a workload keeps between runs; the API body
// that uploads them (AGENTAREA_API_MAX_BODY, 50 MiB) must hold them.
const MaxStateBytes = 40 << 20

const maxStateFiles = 10000

// Labels of a container that keeps files: where, which run it is and what it runs.
const (
	StatePathLabel     = "agentarea.io/state-path"
	StateRevisionLabel = "agentarea.io/state-revision"
	StateCodeLabel     = "agentarea.io/state-code"
)

// ErrStateUnsupported is a host that cannot keep a workload's files.
var ErrStateUnsupported = errors.New("this host cannot keep an MCP server's files between runs")

// Stateful is a Backend that keeps the files of a workload whose spec names a
// StatePath. Create leaves such a workload created and not started.
type Stateful interface {
	// Restore puts the tar state into the workload's StatePath and starts it.
	Restore(ctx context.Context, instanceID string, state []byte) error
	// Save stops the workload and returns what its StatePath holds, as the
	// host archived it, or ErrNotFound; nil for a workload that keeps none.
	Save(ctx context.Context, instanceID string) ([]byte, error)
	// Peek returns the same and leaves the workload running.
	Peek(ctx context.Context, instanceID string) ([]byte, error)
}

// StateError is an archive that is not a workload's files.
type StateError struct{ Reason string }

func (e *StateError) Error() string { return "MCP server files refused: " + e.Reason }

// FailureReason is the reason shown to the caller.
func (e *StateError) FailureReason() string { return e.Reason }

// ValidateStatePath refuses a path that is not a directory of its own.
func ValidateStatePath(p string) error {
	if !path.IsAbs(p) || path.Clean(p) != p || p == "/" || strings.ContainsAny(p, ":,\x00") {
		return &StateError{Reason: fmt.Sprintf("state path %q must be an absolute, clean path below /", p)}
	}
	switch strings.Split(p, "/")[1] {
	case "proc", "sys", "dev", "etc":
		return &StateError{Reason: fmt.Sprintf("state path %q is a system directory", p)}
	}
	return nil
}

// NormalizeState rewrites an archive as regular files and directories only,
// owned by nobody in particular and writable by the server whatever user it
// runs as. root is the leading directory to drop ("" for none).
func NormalizeState(archive []byte, root string) ([]byte, error) {
	in := tar.NewReader(bytes.NewReader(archive))
	var buf bytes.Buffer
	out := tar.NewWriter(&buf)
	var total int64
	files := map[string][]byte{}
	for n := 0; ; n++ {
		h, err := in.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, &StateError{Reason: "not a readable tar archive"}
		}
		if n >= maxStateFiles {
			return nil, &StateError{Reason: fmt.Sprintf("more than %d files", maxStateFiles)}
		}
		name, err := stateName(h.Name, root)
		if err != nil {
			return nil, err
		}
		if name == "" {
			continue
		}
		clean := &tar.Header{Name: name, ModTime: h.ModTime}
		var body []byte
		switch h.Typeflag {
		case tar.TypeDir:
			clean.Typeflag, clean.Name, clean.Mode = tar.TypeDir, name+"/", 0o777
		case tar.TypeReg:
			if h.Size > MaxStateBytes {
				return nil, tooLarge()
			}
			if body, err = io.ReadAll(in); err != nil {
				return nil, &StateError{Reason: "not a readable tar archive"}
			}
			files[name] = body
		case tar.TypeLink:
			target, err := stateName(h.Linkname, root)
			if err != nil {
				return nil, err
			}
			var ok bool
			if body, ok = files[target]; !ok {
				return nil, &StateError{Reason: fmt.Sprintf("entry %q links to a file the archive does not hold", name)}
			}
		default:
			// A browser's lock is a symlink or a socket: it means nothing in the next run.
			continue
		}
		if clean.Typeflag != tar.TypeDir {
			clean.Typeflag, clean.Size, clean.Mode = tar.TypeReg, int64(len(body)), 0o666|h.Mode&0o111
		}
		if total += clean.Size; total > MaxStateBytes {
			return nil, tooLarge()
		}
		if err := out.WriteHeader(clean); err != nil {
			return nil, fmt.Errorf("write state entry %q: %w", name, err)
		}
		if _, err := out.Write(body); err != nil {
			return nil, fmt.Errorf("write state entry %q: %w", name, err)
		}
	}
	if err := out.Close(); err != nil {
		return nil, fmt.Errorf("close state archive: %w", err)
	}
	return buf.Bytes(), nil
}

// MergeState is base with added's entries put over it; both are normalized.
func MergeState(base, added []byte) ([]byte, error) {
	files, parents := map[string]bool{}, map[string]bool{}
	if err := eachEntry(added, func(h *tar.Header, _ io.Reader) error {
		name := strings.TrimSuffix(h.Name, "/")
		if h.Typeflag == tar.TypeDir {
			parents[name] = true
		} else {
			files[name] = true
		}
		for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
			parents[dir] = true
		}
		return nil
	}); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	out := tar.NewWriter(&buf)
	put := func(h *tar.Header, body io.Reader) error {
		if err := out.WriteHeader(h); err != nil {
			return err
		}
		_, err := io.Copy(out, body)
		return err
	}
	if err := eachEntry(base, func(h *tar.Header, body io.Reader) error {
		name := strings.TrimSuffix(h.Name, "/")
		if h.Typeflag != tar.TypeDir && parents[name] {
			return nil
		}
		for at := name; at != "."; at = path.Dir(at) {
			if files[at] {
				return nil
			}
		}
		return put(h, body)
	}); err != nil {
		return nil, err
	}
	if err := eachEntry(added, put); err != nil {
		return nil, err
	}
	if err := out.Close(); err != nil {
		return nil, fmt.Errorf("close state archive: %w", err)
	}
	// Two archives within the limits may exceed them together.
	return NormalizeState(buf.Bytes(), "")
}

func eachEntry(archive []byte, fn func(*tar.Header, io.Reader) error) error {
	in := tar.NewReader(bytes.NewReader(archive))
	for {
		h, err := in.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err == nil {
			err = fn(h, in)
		}
		if err != nil {
			return fmt.Errorf("merge state archives: %w", err)
		}
	}
}

func tooLarge() error {
	return &StateError{Reason: fmt.Sprintf("larger than %d MiB", MaxStateBytes>>20)}
}

func stateName(raw, root string) (string, error) {
	if strings.HasPrefix(raw, "/") || strings.ContainsRune(raw, 0) {
		return "", &StateError{Reason: fmt.Sprintf("entry %q is not a relative path", raw)}
	}
	for _, part := range strings.Split(raw, "/") {
		if part == ".." {
			return "", &StateError{Reason: fmt.Sprintf("entry %q leaves the directory", raw)}
		}
	}
	name := path.Clean(raw)
	if root != "" {
		if name == root {
			return "", nil
		}
		rest, ok := strings.CutPrefix(name, root+"/")
		if !ok {
			return "", &StateError{Reason: fmt.Sprintf("entry %q is outside %q", raw, root)}
		}
		name = rest
	}
	if name == "." {
		return "", nil
	}
	return name, nil
}
