package sandboxruntime

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// memTaskFiles is a task's file store: path → content, and paths stored without a sha256.
type memTaskFiles struct {
	mu       sync.Mutex
	files    map[string]string
	noDigest map[string]bool
	saveErr  error
	saved    []string
	marked   bool
	events   *fakeExternalProvider
}

func sum(data string) string {
	s := sha256.Sum256([]byte(data))
	return hex.EncodeToString(s[:])
}

func (f *memTaskFiles) SavedDigest(_ context.Context, _, _, relative string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	data, ok := f.files[relative]
	if !ok || f.noDigest[relative] {
		return "", nil
	}
	return sum(data), nil
}

func (f *memTaskFiles) SavedSizes(context.Context, string, string) (map[string]int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[string]int64{}
	for p, data := range f.files {
		out[p] = int64(len(data))
	}
	return out, nil
}

func (f *memTaskFiles) SaveFile(_ context.Context, _, _, relative string, body io.Reader, size int64, digest string) error {
	data, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.saveErr != nil {
		return f.saveErr
	}
	if int64(len(data)) != size || sum(string(data)) != digest {
		return errors.New("saved bytes do not match their size and digest")
	}
	f.files[relative] = string(data)
	delete(f.noDigest, relative)
	f.saved = append(f.saved, relative)
	if f.events != nil {
		f.events.record("save " + relative)
	}
	return nil
}

func (f *memTaskFiles) MarkSaved(context.Context, string, string, time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.marked = true
	return nil
}

func (f *memTaskFiles) savedPaths() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Sorted(slices.Values(f.saved))
}

// sandboxWithFiles is a manager whose task-1 sandbox is live and holds files.
func sandboxWithFiles(t *testing.T, files map[string]string, stored *memTaskFiles) (*Manager, *fakeExternalProvider, *bytes.Buffer) {
	t.Helper()
	manager, provider := newTestManager(t)
	var logged bytes.Buffer
	stored.events = provider
	manager.SetTaskFileStore(stored, slog.New(slog.NewTextHandler(&logged, nil)))
	if _, err := manager.ExecuteSandbox(context.Background(), limitedRequest); err != nil {
		t.Fatal(err)
	}
	provider.mu.Lock()
	provider.files = map[string][]byte{}
	for p, data := range files {
		provider.files[WorkspaceRoot+"/"+p] = []byte(data)
	}
	provider.mu.Unlock()
	return manager, provider, &logged
}

func TestRetiringASandboxSavesItsChangedFilesFirst(t *testing.T) {
	stored := &memTaskFiles{files: map[string]string{"same.md": "same", "legacy.md": "old bytes, no sha256"}, noDigest: map[string]bool{"legacy.md": true}}
	manager, provider, _ := sandboxWithFiles(t, map[string]string{
		"report.md": "# report", "same.md": "same", "legacy.md": "old bytes, no sha256",
		"site/dist/app.js": "built", "target/release/app": "built", ".git/HEAD": "ref: main",
		"work/node_modules/left-pad.js": "a package", "inputs/skills/smeta/SKILL.md": "skill",
		".agentarea/executions/x/stdout.txt": "own",
	}, stored)
	provider.digests = true

	if err := manager.RetireSandboxTask(context.Background(), "workspace-1", "task-1", 0); err != nil {
		t.Fatal(err)
	}
	want := []string{".git/HEAD", "legacy.md", "report.md", "site/dist/app.js", "target/release/app"}
	if got := stored.savedPaths(); !slices.Equal(got, want) {
		t.Fatalf("saved %v, want %v: build output and history are kept, caches, skills and the sandbox's own are not", got, want)
	}
	if !stored.marked {
		t.Fatal("no marker says the task's files were saved")
	}
	events := provider.recordedEvents()
	if last := slices.Index(events, "delete"); last < 0 || slices.ContainsFunc(events[last:], func(e string) bool { return strings.HasPrefix(e, "save ") }) {
		t.Fatalf("events %v: every save comes before the delete", events)
	}
	if slices.Contains(provider.opened, WorkspaceRoot+"/same.md") {
		t.Fatalf("opened %v: a file the sandbox's digest says is saved is not read", provider.opened)
	}
	if _, err := manager.store.Get(context.Background(), provider.Name(), "workspace-1", "task-1"); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("session after retirement: %v", err)
	}
}

func TestWithoutDigestsEveryFileIsReadAndOnlyChangesSaved(t *testing.T) {
	stored := &memTaskFiles{files: map[string]string{"same.md": "same"}}
	manager, provider, _ := sandboxWithFiles(t, map[string]string{"same.md": "same", "new.md": "new"}, stored)

	if err := manager.RetireSandboxTask(context.Background(), "workspace-1", "task-1", 0); err != nil {
		t.Fatal(err)
	}
	if got := stored.savedPaths(); !slices.Equal(got, []string{"new.md"}) {
		t.Fatalf("saved %v", got)
	}
	if !slices.Contains(provider.opened, WorkspaceRoot+"/same.md") {
		t.Fatal("without the sandbox's digests every file is read to compare it")
	}
}

func TestAFileThatCanNeverBeSavedDoesNotKeepTheSandbox(t *testing.T) {
	stored := &memTaskFiles{files: map[string]string{}}
	manager, provider, logged := sandboxWithFiles(t, map[string]string{
		"big.bin": strings.Repeat("x", int(testWorkspaceLimits().MaxFileBytes)+1), "report.md": "# report",
	}, stored)
	provider.digests = true

	if err := manager.RetireSandboxTask(context.Background(), "workspace-1", "task-1", 0); err != nil {
		t.Fatal(err)
	}
	if got := stored.savedPaths(); !slices.Equal(got, []string{"report.md"}) {
		t.Fatalf("saved %v: what can be saved is", got)
	}
	if provider.deleteCount() != 1 || !strings.Contains(logged.String(), "path=big.bin") || !strings.Contains(logged.String(), "file limit") {
		t.Fatalf("deletes %d, log %s: the file is logged and left, the sandbox still goes", provider.deleteCount(), logged.String())
	}
}

func TestAFileOverTheTasksQuotaIsLeftAndLogged(t *testing.T) {
	limits := testWorkspaceLimits()
	stored := &memTaskFiles{files: map[string]string{"old.bin": strings.Repeat("o", int(limits.MaxBytes)-4)}}
	manager, provider, logged := sandboxWithFiles(t, map[string]string{"old.bin": strings.Repeat("o", int(limits.MaxBytes)-4), "huge.csv": "a,b,c,d,e,f"}, stored)
	provider.digests = true

	if err := manager.RetireSandboxTask(context.Background(), "workspace-1", "task-1", 0); err != nil {
		t.Fatal(err)
	}
	if len(stored.savedPaths()) != 0 || provider.deleteCount() != 1 || !strings.Contains(logged.String(), "path=huge.csv") {
		t.Fatalf("saved %v, deletes %d, log %s", stored.savedPaths(), provider.deleteCount(), logged.String())
	}
}

func TestATransientFailureKeepsTheSandbox(t *testing.T) {
	for name, fail := range map[string]func(*fakeExternalProvider, *memTaskFiles){
		"read": func(p *fakeExternalProvider, _ *memTaskFiles) {
			p.openErr = map[string]error{WorkspaceRoot + "/report.md": errors.New("envd: connection reset by peer")}
		},
		"save": func(_ *fakeExternalProvider, f *memTaskFiles) { f.saveErr = errors.New("s3: 503 slow down") },
	} {
		t.Run(name, func(t *testing.T) {
			stored := &memTaskFiles{files: map[string]string{}}
			manager, provider, _ := sandboxWithFiles(t, map[string]string{"report.md": "# report"}, stored)
			provider.digests = true
			fail(provider, stored)

			if err := manager.RetireSandboxTask(context.Background(), "workspace-1", "task-1", 0); err == nil {
				t.Fatal("a release that could not save a file must fail")
			}
			if provider.deleteCount() != 0 || stored.marked {
				t.Fatalf("deletes %d, marked %v: the sandbox went before its file was saved", provider.deleteCount(), stored.marked)
			}
			if _, err := manager.store.Get(context.Background(), provider.Name(), "workspace-1", "task-1"); err != nil {
				t.Fatalf("the session is kept for the next pass: %v", err)
			}
		})
	}
}

func TestAFileGoneBeforeItIsReadIsNotAFailure(t *testing.T) {
	stored := &memTaskFiles{files: map[string]string{}}
	manager, provider, _ := sandboxWithFiles(t, map[string]string{"report.md": "# report", "tmp.lock": "x"}, stored)
	provider.digests = true
	provider.openErr = map[string]error{WorkspaceRoot + "/tmp.lock": ErrFileNotFound}

	if err := manager.RetireSandboxTask(context.Background(), "workspace-1", "task-1", 0); err != nil {
		t.Fatal(err)
	}
	if got := stored.savedPaths(); !slices.Equal(got, []string{"report.md"}) || provider.deleteCount() != 1 {
		t.Fatalf("saved %v, deletes %d", got, provider.deleteCount())
	}
}

func TestAnEndedLeaseIsSavedAndReleasedByTheReaper(t *testing.T) {
	stored := &memTaskFiles{files: map[string]string{}}
	manager, provider, _ := sandboxWithFiles(t, map[string]string{"report.md": "# report"}, stored)
	provider.digests = true
	ctx := context.Background()

	if n, err := manager.ReapExpired(ctx, time.Now()); err != nil || n != 0 {
		t.Fatalf("reaped %d before the lease ended: %v", n, err)
	}
	if n, err := manager.ReapExpired(ctx, time.Now().Add(2*time.Minute)); err != nil || n != 1 {
		t.Fatalf("reaped %d after the lease ended: %v", n, err)
	}
	if got := stored.savedPaths(); !slices.Equal(got, []string{"report.md"}) || provider.deleteCount() != 1 {
		t.Fatalf("saved %v, deletes %d: the lease's end saves the files, then frees the slot", got, provider.deleteCount())
	}
	if n, err := manager.ReapExpired(ctx, time.Now().Add(time.Hour)); err != nil || n != 0 {
		t.Fatalf("a reaped sandbox was reaped again: %d %v", n, err)
	}
}

func TestAReapThatCannotSaveKeepsTheSandboxForTheNextPass(t *testing.T) {
	stored := &memTaskFiles{files: map[string]string{}, saveErr: errors.New("s3: 503 slow down")}
	manager, provider, _ := sandboxWithFiles(t, map[string]string{"report.md": "# report"}, stored)
	provider.digests = true
	later := time.Now().Add(2 * time.Minute)

	if _, err := manager.ReapExpired(context.Background(), later); err == nil {
		t.Fatal("a failed save must be reported")
	}
	if provider.deleteCount() != 0 {
		t.Fatal("the sandbox went before its file was saved")
	}
	stored.mu.Lock()
	stored.saveErr = nil
	stored.mu.Unlock()
	if n, err := manager.ReapExpired(context.Background(), later); err != nil || n != 1 || provider.deleteCount() != 1 {
		t.Fatalf("next pass reaped %d (%v), deletes %d", n, err, provider.deleteCount())
	}
}

func TestTheProviderKeepsASandboxPastItsLeaseForTheSave(t *testing.T) {
	manager, provider := newTestManager(t)
	manager.SetSaveGrace(5 * time.Minute)
	if _, err := manager.ExecuteSandbox(context.Background(), limitedRequest); err != nil {
		t.Fatal(err)
	}
	provider.mu.Lock()
	ttls := slices.Clone(provider.renewTTLs)
	provider.mu.Unlock()
	if len(ttls) == 0 || ttls[len(ttls)-1] != time.Minute+5*time.Minute {
		t.Fatalf("provider leases %v, want the idle lease plus the save grace", ttls)
	}
	session, err := manager.store.Get(context.Background(), provider.Name(), "workspace-1", "task-1")
	if err != nil || session.ExpiresAt.After(time.Now().Add(2*time.Minute)) {
		t.Fatalf("manager lease ends %v (%v), want the idle lease alone", session.ExpiresAt, err)
	}
}

func TestShorteningALeaseOnlyEverBringsItsEndCloser(t *testing.T) {
	manager, provider := newTestManager(t)
	ctx := context.Background()
	if err := manager.ShortenLease(ctx, "workspace-1", "task-1", 0); err != nil {
		t.Fatalf("a task with no sandbox: %v", err)
	}
	if _, err := manager.ExecuteSandbox(ctx, limitedRequest); err != nil {
		t.Fatal(err)
	}
	if err := manager.ShortenLease(ctx, "workspace-1", "task-1", time.Hour); err != nil {
		t.Fatal(err)
	}
	session, _ := manager.store.Get(ctx, provider.Name(), "workspace-1", "task-1")
	if session.ExpiresAt.After(time.Now().Add(2 * time.Minute)) {
		t.Fatalf("a longer ttl extended the lease to %v", session.ExpiresAt)
	}
	if err := manager.ShortenLease(ctx, "workspace-1", "task-1", 0); err != nil {
		t.Fatal(err)
	}
	if n, err := manager.ReapExpired(ctx, time.Now().Add(time.Second)); err != nil || n != 1 {
		t.Fatalf("a lease shortened to now is reaped on the next pass: %d %v", n, err)
	}
}
