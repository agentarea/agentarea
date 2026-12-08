package sandboxruntime

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	sandboxapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/sandboxcontract"
)

// TaskFileStore is the task's file store a sandbox's files are saved into before the sandbox
// goes; a sandbox started for the task later is hydrated from it.
type TaskFileStore interface {
	// SavedDigest is the stored file's sha256; "" when there is none or it was stored without one.
	SavedDigest(ctx context.Context, workspaceID, taskID, relative string) (string, error)
	// SavedSizes is every stored file's size, by path.
	SavedSizes(ctx context.Context, workspaceID, taskID string) (map[string]int64, error)
	SaveFile(ctx context.Context, workspaceID, taskID, relative string, body io.Reader, size int64, digest string) error
	// MarkSaved records that the task's sandbox files were saved.
	MarkSaved(ctx context.Context, workspaceID, taskID string, at time.Time) error
}

const (
	// saveReads bounds the files one save reads at once.
	saveReads = 4
	// digestTimeoutSeconds bounds the command that digests a sandbox's files.
	digestTimeoutSeconds = 300
)

// digestScript prints "<sha256> <json path>" for each regular file under the working
// directory, but the sandbox's own area and the directories argv[1] names (base64 JSON).
const digestScript = `import base64, hashlib, json, os, sys
skip = set(json.loads(base64.b64decode(sys.argv[1])))
root = "/workspace"
for d, dirs, files in os.walk(root):
    dirs[:] = [x for x in dirs if x not in skip and not (d == root and x == ".agentarea")]
    for f in files:
        p = os.path.join(d, f)
        if os.path.islink(p) or not os.path.isfile(p):
            continue
        h = hashlib.sha256()
        try:
            with open(p, "rb") as fh:
                for c in iter(lambda: fh.read(1 << 20), b""):
                    h.update(c)
        except OSError:
            continue
        print(h.hexdigest(), json.dumps(os.path.relpath(p, root)))
`

// SetTaskFileStore makes every delete of a live sandbox save its files first; it must be
// called before the manager serves work.
func (m *Manager) SetTaskFileStore(store TaskFileStore, log *slog.Logger) {
	m.files, m.log = store, log
}

// SavesFiles is whether a sandbox's files are saved before it goes.
func (m *Manager) SavesFiles() bool { return m.files != nil }

// errFileRefused is a file the task's file store never takes: over the file size limit or
// the task's quota. It is left behind, logged; it never keeps the sandbox.
var errFileRefused = errors.New("sandbox file cannot be saved")

// saveSession saves every file of the live session that its task's files lack or hold
// otherwise, but package caches, the sandbox's own area and activated skills, which are
// references. A file that can never be saved is logged and left; any other failure returns,
// and the caller keeps the sandbox for a later attempt.
func (m *Manager) saveSession(ctx context.Context, session *Session) error {
	if m.files == nil {
		return nil
	}
	ws, task := session.WorkspaceID, session.TaskID
	listed, err := m.provider.ListFiles(ctx, session, WorkspaceRoot)
	if err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			return err
		}
		return fmt.Errorf("list the sandbox files to save: %w", err)
	}
	sums := m.sandboxDigests(ctx, session)
	stored, err := m.files.SavedSizes(ctx, ws, task)
	if err != nil {
		return fmt.Errorf("read the task's saved files: %w", err)
	}
	s := &sessionSave{m: m, ctx: ctx, session: session, stored: stored}
	for _, total := range stored {
		s.bytes += total
	}
	var todo []string
	for _, absolute := range listed {
		relative, err := relativeSandboxPath(absolute)
		if err != nil || !kept(relative) {
			continue
		}
		if sum, ok := sums[relative]; ok {
			had, err := m.files.SavedDigest(ctx, ws, task, relative)
			if err != nil {
				return err
			}
			if had == sum {
				continue
			}
		}
		todo = append(todo, relative)
	}
	if err := s.saveAll(todo); err != nil {
		return err
	}
	return m.files.MarkSaved(ctx, ws, task, time.Now().UTC())
}

// kept is a sandbox file its task keeps when the sandbox goes.
func kept(relative string) bool {
	return relative != sandboxapi.PrivateDir && !strings.HasPrefix(relative, sandboxapi.PrivateDir+"/") &&
		!strings.HasPrefix(relative, "inputs/skills/") && !sandboxapi.InCache(relative)
}

// sandboxDigests is each sandbox file's sha256, computed in the sandbox by a command run on
// the live session, which neither creates a sandbox nor waits for one; nil when it cannot
// tell, and every file is read.
func (m *Manager) sandboxDigests(ctx context.Context, session *Session) map[string]string {
	skip, err := json.Marshal(sandboxapi.CacheDirs())
	if err != nil {
		return nil
	}
	result, err := m.provider.ExecuteQuiescent(ctx, session, QuiescentExecution{
		Request: sandboxcontract.ExecuteRequest{
			WorkspaceID: session.WorkspaceID, TaskID: session.TaskID, TimeoutSeconds: digestTimeoutSeconds,
			CommandBody: "python3 -c '" + digestScript + "' " + base64.StdEncoding.EncodeToString(skip), StdoutMaxBytes: maxOutputCaptureBytes,
		},
		Supervisor: m.manifest.ExecutionSupervisor, MaxFileBytes: m.limits.MaxFileBytes,
	})
	if err != nil || result == nil || result.ExitCode != 0 {
		m.logger().WarnContext(ctx, "the sandbox's file digests are unknown; every file is read to save it",
			"task_id", session.TaskID, "error", err)
		return nil
	}
	sums := map[string]string{}
	for line := range strings.Lines(result.Stdout) {
		sum, name, ok := strings.Cut(strings.TrimRight(line, "\n"), " ")
		var relative string
		if !ok || len(sum) != 64 || json.Unmarshal([]byte(name), &relative) != nil {
			continue
		}
		sums[relative] = sum
	}
	return sums
}

func (m *Manager) logger() *slog.Logger {
	if m.log == nil {
		return slog.New(slog.DiscardHandler)
	}
	return m.log
}

// sessionSave is one save of a session's files, holding what the task's quota has left.
type sessionSave struct {
	m       *Manager
	ctx     context.Context
	session *Session
	mu      sync.Mutex
	stored  map[string]int64
	bytes   int64
}

// saveAll saves each file, saveReads at a time; the first failure that is not a refused file
// ends the save.
func (s *sessionSave) saveAll(todo []string) error {
	ctx, cancel := context.WithCancel(s.ctx)
	defer cancel()
	paths := make(chan string)
	var failed error
	var once sync.Once
	var workers sync.WaitGroup
	for range min(saveReads, len(todo)) {
		workers.Go(func() {
			for relative := range paths {
				err := s.save(ctx, relative)
				switch {
				case err == nil:
				case errors.Is(err, errFileRefused):
					s.m.logger().WarnContext(ctx, "a sandbox file is not saved before its sandbox goes",
						"task_id", s.session.TaskID, "path", relative, "reason", err.Error())
				default:
					once.Do(func() {
						failed = err
						cancel()
					})
				}
			}
		})
	}
	for _, relative := range todo {
		select {
		case paths <- relative:
		case <-ctx.Done():
		}
		if ctx.Err() != nil {
			break
		}
	}
	close(paths)
	workers.Wait()
	if failed != nil {
		return failed
	}
	return s.ctx.Err()
}

// save reads one file from the sandbox, spooled to disk to learn its sha256, and stores it
// unless the task's files already hold it.
func (s *sessionSave) save(ctx context.Context, relative string) error {
	ws, task := s.session.WorkspaceID, s.session.TaskID
	absolute, err := sandboxPath(relative)
	if err != nil {
		return fmt.Errorf("%w: %w", errFileRefused, err)
	}
	download, err := s.m.provider.OpenFile(ctx, s.session, absolute)
	if errors.Is(err, ErrFileNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s to save it: %w", relative, err)
	}
	defer func() { _ = download.Content.Close() }()
	if download.Size > s.m.limits.MaxFileBytes {
		return fmt.Errorf("%w: %d bytes is over the %d-byte file limit", errFileRefused, download.Size, s.m.limits.MaxFileBytes)
	}
	spool, err := os.CreateTemp("", "agentarea-sandbox-save-*")
	if err != nil {
		return fmt.Errorf("spool %s: %w", relative, err)
	}
	defer func() {
		_ = spool.Close()
		_ = os.Remove(spool.Name())
	}()
	hasher := sha256.New()
	size, err := io.Copy(io.MultiWriter(spool, hasher), io.LimitReader(download.Content, s.m.limits.MaxFileBytes+1))
	if err != nil {
		return fmt.Errorf("read %s to save it: %w", relative, err)
	}
	if size > s.m.limits.MaxFileBytes {
		return fmt.Errorf("%w: over the %d-byte file limit", errFileRefused, s.m.limits.MaxFileBytes)
	}
	sum := hex.EncodeToString(hasher.Sum(nil))
	had, err := s.m.files.SavedDigest(ctx, ws, task, relative)
	if err != nil {
		return err
	}
	if had == sum {
		return nil
	}
	if err := s.reserve(relative, size); err != nil {
		return err
	}
	if _, err := spool.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return s.m.files.SaveFile(ctx, ws, task, relative, spool, size, sum)
}

// reserve counts relative's size against the task's quota, refusing a file that would exceed it.
func (s *sessionSave) reserve(relative string, size int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	was, had := s.stored[relative]
	files, total := len(s.stored), s.bytes-was+size
	if !had {
		files++
	}
	if files > s.m.limits.MaxFiles {
		return fmt.Errorf("%w: the task would hold %d files; the limit is %d", errFileRefused, files, s.m.limits.MaxFiles)
	}
	if total > s.m.limits.MaxBytes {
		return fmt.Errorf("%w: the task would hold %d bytes; the limit is %d", errFileRefused, total, s.m.limits.MaxBytes)
	}
	s.stored[relative], s.bytes = size, total
	return nil
}
