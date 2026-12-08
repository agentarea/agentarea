package sandboxruntime

import (
	"context"
	"encoding/base64"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/sandboxcontract"
)

// pausingProvider is the fake provider with the pause capability. A paused sandbox refuses
// what a paused sandbox cannot do, so a test sees the manager resume before it renews.
type pausingProvider struct {
	*fakeExternalProvider
	paused      bool
	pauses      int
	resumes     int
	keeps       []time.Duration
	resumeTTLs  []time.Duration
	pauseErr    error
	resumeErr   error
	resumeDelay time.Duration
	lists       int
}

func (p *pausingProvider) Pause(_ context.Context, _ *Session, keep time.Duration) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.events = append(p.events, "pause")
	if p.pauseErr != nil {
		return p.pauseErr
	}
	p.pauses++
	p.paused = true
	p.keeps = append(p.keeps, keep)
	return nil
}

func (p *pausingProvider) Resume(_ context.Context, _ *Session, ttl time.Duration) error {
	p.mu.Lock()
	delay := p.resumeDelay
	p.mu.Unlock()
	time.Sleep(delay)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.events = append(p.events, "resume")
	if p.resumeErr != nil {
		return p.resumeErr
	}
	p.resumes++
	p.paused = false
	p.resumeTTLs = append(p.resumeTTLs, ttl)
	return nil
}

func (p *pausingProvider) Create(ctx context.Context, req CreateRequest) (*Session, error) {
	p.mu.Lock()
	p.paused = false
	p.mu.Unlock()
	return p.fakeExternalProvider.Create(ctx, req)
}

func (p *pausingProvider) Renew(ctx context.Context, session *Session, ttl time.Duration) error {
	p.mu.Lock()
	paused := p.paused
	p.events = append(p.events, "renew")
	p.mu.Unlock()
	if paused {
		return errors.New("a paused sandbox cannot be renewed")
	}
	return p.fakeExternalProvider.Renew(ctx, session, ttl)
}

func (p *pausingProvider) ListFiles(ctx context.Context, session *Session, prefix string) ([]string, error) {
	p.mu.Lock()
	p.lists++
	paused := p.paused
	p.mu.Unlock()
	if paused {
		return nil, errors.New("a paused sandbox cannot list its files")
	}
	return p.fakeExternalProvider.ListFiles(ctx, session, prefix)
}

func (p *pausingProvider) counts() (pauses, resumes, deletes, lists int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.pauses, p.resumes, p.deletes, p.lists
}

const testPauseTTL = 30 * time.Minute

// pausedSandbox is a manager with pause on whose task-1 sandbox ran a command and holds a
// file; the reaper has not passed yet.
func pausingSandbox(t *testing.T, stored *memTaskFiles) (*Manager, *pausingProvider) {
	t.Helper()
	manager, fake := newTestManager(t)
	provider := &pausingProvider{fakeExternalProvider: fake}
	manager.provider = provider
	stored.events = fake
	manager.SetTaskFileStore(stored, nil)
	manager.SetSaveGrace(5 * time.Minute)
	if err := manager.SetPauseTTL(testPauseTTL); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.ExecuteSandbox(context.Background(), limitedRequest); err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	fake.files = map[string][]byte{WorkspaceRoot + "/report.md": []byte("# report")}
	fake.digests = true
	fake.mu.Unlock()
	return manager, provider
}

func storedSession(t *testing.T, manager *Manager) *Session {
	t.Helper()
	session, err := manager.store.Get(context.Background(), manager.provider.Name(), "workspace-1", "task-1")
	if err != nil {
		t.Fatalf("session: %v", err)
	}
	return session
}

func TestAnEndedLeaseSavesThenPausesTheSandboxWhenPauseIsOn(t *testing.T) {
	stored := &memTaskFiles{files: map[string]string{}}
	manager, provider := pausingSandbox(t, stored)
	observer := &lifecycleObserverStub{}
	manager.SetLifecycleObserver(observer)
	now := time.Now().Add(2 * time.Minute)

	if n, err := manager.ReapExpired(context.Background(), now); err != nil || n != 0 {
		t.Fatalf("reaped %d (%v): a paused sandbox is not deleted", n, err)
	}
	pauses, _, deletes, _ := provider.counts()
	if pauses != 1 || deletes != 0 {
		t.Fatalf("pauses %d, deletes %d", pauses, deletes)
	}
	if got := stored.savedPaths(); !slices.Equal(got, []string{"report.md"}) {
		t.Fatalf("saved %v: the files are saved before the sandbox pauses", got)
	}
	events := provider.recordedEvents()
	if pause := slices.Index(events, "pause"); pause < 0 || slices.Index(events, "save report.md") > pause {
		t.Fatalf("events %v: the save comes before the pause", events)
	}
	if provider.keeps[0] != testPauseTTL+5*time.Minute {
		t.Fatalf("provider keeps the paused sandbox %s, want the pause TTL plus the save grace", provider.keeps[0])
	}
	session := storedSession(t, manager)
	if !session.Paused || session.ExpiresAt.Before(time.Now().Add(testPauseTTL-time.Minute)) {
		t.Fatalf("session paused=%v until %v, want paused for the pause TTL", session.Paused, session.ExpiresAt)
	}
	observer.mu.Lock()
	states := slices.Clone(observer.leases)
	observer.mu.Unlock()
	if !slices.Contains(states, "paused") {
		t.Fatalf("observed lease states %v, want paused", states)
	}
	if n, err := manager.ReapExpired(context.Background(), now.Add(time.Minute)); err != nil || n != 0 {
		t.Fatalf("a paused sandbox within its pause TTL was reaped: %d %v", n, err)
	}
}

func TestAPausedSandboxWhoseTimeEndsIsDeletedWithoutResuming(t *testing.T) {
	stored := &memTaskFiles{files: map[string]string{}}
	manager, provider := pausingSandbox(t, stored)
	ctx := context.Background()
	if _, err := manager.ReapExpired(ctx, time.Now().Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	_, _, _, listsAtPause := provider.counts()

	if n, err := manager.ReapExpired(ctx, time.Now().Add(2*testPauseTTL)); err != nil || n != 1 {
		t.Fatalf("reaped %d (%v), want the paused sandbox deleted", n, err)
	}
	_, resumes, deletes, lists := provider.counts()
	if resumes != 0 || deletes != 1 || lists != listsAtPause {
		t.Fatalf("resumes %d, deletes %d, lists %d (was %d): the files were saved at pause, a paused sandbox is deleted as it is", resumes, deletes, lists, listsAtPause)
	}
	if _, err := manager.store.Get(ctx, provider.Name(), "workspace-1", "task-1"); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("session after delete: %v", err)
	}
}

func TestAPausedSandboxTheProviderLostIsForgotten(t *testing.T) {
	manager, provider := pausingSandbox(t, &memTaskFiles{files: map[string]string{}})
	ctx := context.Background()
	if _, err := manager.ReapExpired(ctx, time.Now().Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	provider.mu.Lock()
	provider.deleteErr = ErrSessionNotFound
	provider.mu.Unlock()

	if n, err := manager.ReapExpired(ctx, time.Now().Add(2*testPauseTTL)); err != nil || n != 1 {
		t.Fatalf("reaped %d (%v): a sandbox the provider no longer has is already gone", n, err)
	}
	if _, err := manager.store.Get(ctx, provider.Name(), "workspace-1", "task-1"); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("session after delete: %v", err)
	}
}

func TestDemandOnAPausedSandboxResumesItThenRenewsItsLease(t *testing.T) {
	manager, provider := pausingSandbox(t, &memTaskFiles{files: map[string]string{}})
	ctx := context.Background()
	if _, err := manager.ReapExpired(ctx, time.Now().Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	before := len(provider.recordedEvents())

	if _, err := manager.ExecuteSandbox(ctx, limitedRequest); err != nil {
		t.Fatalf("execute on a paused sandbox: %v", err)
	}
	_, resumes, deletes, _ := provider.counts()
	if resumes != 1 || deletes != 0 || provider.createCount() != 1 {
		t.Fatalf("resumes %d, deletes %d, creates %d: the same sandbox is resumed", resumes, deletes, provider.createCount())
	}
	if provider.resumeTTLs[0] != manager.activeLeaseTTL+5*time.Minute {
		t.Fatalf("resumed for %s, want the active lease plus the save grace", provider.resumeTTLs[0])
	}
	events := provider.recordedEvents()[before:]
	if resume := slices.Index(events, "resume"); resume < 0 || slices.Index(events, "renew") < resume {
		t.Fatalf("events %v: the sandbox resumes before its lease is renewed", events)
	}
	if session := storedSession(t, manager); session.Paused {
		t.Fatal("a resumed sandbox is still recorded as paused")
	}
}

func TestEveryPathThatBindsTheSandboxResumesIt(t *testing.T) {
	for name, bind := range map[string]func(context.Context, *Manager) error{
		"list": func(ctx context.Context, m *Manager) error {
			_, err := m.SandboxFileList(ctx, "workspace-1", "task-1", "")
			return err
		},
		"download": func(ctx context.Context, m *Manager) error {
			download, err := m.SandboxFileDownload(ctx, "workspace-1", "task-1", "report.md")
			if err == nil {
				err = download.Content.Close()
			}
			return err
		},
		"upload": func(ctx context.Context, m *Manager) error {
			_, err := m.SandboxFilePut(ctx, sandboxcontract.FilePutRequest{
				WorkspaceID: "workspace-1", TaskID: "task-1", Path: "notes.md",
				ContentBase64: base64.StdEncoding.EncodeToString([]byte("notes")),
			})
			return err
		},
		"hydration": func(ctx context.Context, m *Manager) error {
			return m.EnsureWorkspaceHydrated(ctx, "workspace-1", "task-1", sum("revision"),
				func(context.Context) error { return nil }, func(context.Context, string) error { return nil })
		},
	} {
		t.Run(name, func(t *testing.T) {
			manager, provider := pausingSandbox(t, &memTaskFiles{files: map[string]string{}})
			ctx := context.Background()
			if _, err := manager.ReapExpired(ctx, time.Now().Add(2*time.Minute)); err != nil {
				t.Fatal(err)
			}
			if err := bind(ctx, manager); err != nil {
				t.Fatal(err)
			}
			if _, resumes, _, _ := provider.counts(); resumes != 1 {
				t.Fatalf("resumes %d", resumes)
			}
		})
	}
}

func TestAPausedSandboxTheProviderLostIsRehydratedOnDemand(t *testing.T) {
	manager, provider := pausingSandbox(t, &memTaskFiles{files: map[string]string{}})
	ctx := context.Background()
	if _, err := manager.ReapExpired(ctx, time.Now().Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	provider.mu.Lock()
	provider.resumeErr = ErrSessionNotFound
	provider.mu.Unlock()

	if _, err := manager.ExecuteSandbox(ctx, limitedRequest); !errors.Is(err, ErrWorkspaceRehydration) {
		t.Fatalf("execute on a lost paused sandbox = %v, want a rehydration", err)
	}
	if _, err := manager.store.Get(ctx, provider.Name(), "workspace-1", "task-1"); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("the lost binding is kept: %v", err)
	}
	if _, err := manager.ExecuteSandbox(ctx, limitedRequest); err != nil {
		t.Fatalf("the next demand: %v", err)
	}
	if provider.createCount() != 2 {
		t.Fatalf("creates %d, want a fresh sandbox", provider.createCount())
	}
}

func TestAPauseThatFailsKeepsTheSandboxRunningForTheNextPass(t *testing.T) {
	manager, provider := pausingSandbox(t, &memTaskFiles{files: map[string]string{}})
	ctx := context.Background()
	provider.mu.Lock()
	provider.pauseErr = errors.New("503: the sandbox is being snapshotted")
	renewsBefore := provider.renews
	provider.mu.Unlock()
	later := time.Now().Add(2 * time.Minute)

	if _, err := manager.ReapExpired(ctx, later); err == nil {
		t.Fatal("a failed pause must be reported")
	}
	if session := storedSession(t, manager); session.Paused || session.ExpiresAt.After(later) {
		t.Fatalf("session paused=%v until %v: it stays running and due", session.Paused, session.ExpiresAt)
	}
	provider.mu.Lock()
	renews := provider.renews - renewsBefore
	provider.pauseErr = nil
	provider.mu.Unlock()
	if renews != 0 {
		t.Fatalf("renewed %d times: a sandbox that failed to pause must not outlive its lease", renews)
	}
	if _, err := manager.ReapExpired(ctx, later); err != nil {
		t.Fatal(err)
	}
	if pauses, _, deletes, _ := provider.counts(); pauses != 1 || deletes != 0 {
		t.Fatalf("pauses %d, deletes %d: the next pass pauses it", pauses, deletes)
	}
}

func TestTwoDemandsOnAPausedSandboxResumeItOnce(t *testing.T) {
	manager, provider := pausingSandbox(t, &memTaskFiles{files: map[string]string{}})
	ctx := context.Background()
	if _, err := manager.ReapExpired(ctx, time.Now().Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	provider.mu.Lock()
	provider.resumeDelay = 100 * time.Millisecond
	provider.mu.Unlock()

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Go(func() {
			_, errs[i] = manager.ExecuteSandbox(ctx, limitedRequest)
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
	if _, resumes, _, _ := provider.counts(); resumes != 1 {
		t.Fatalf("resumes %d, want one", resumes)
	}
}

func TestRetiringAPausedSandboxDeletesItWithoutResuming(t *testing.T) {
	manager, provider := pausingSandbox(t, &memTaskFiles{files: map[string]string{}})
	ctx := context.Background()
	if _, err := manager.ReapExpired(ctx, time.Now().Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}

	if err := manager.RetireSandboxTask(ctx, "workspace-1", "task-1", time.Minute); err != nil {
		t.Fatalf("retire with an idle lease: %v", err)
	}
	if session := storedSession(t, manager); !session.Paused {
		t.Fatal("an idle retirement resumed a paused sandbox")
	}
	if err := manager.RetireSandboxTask(ctx, "workspace-1", "task-1", 0); err != nil {
		t.Fatal(err)
	}
	if _, resumes, deletes, _ := provider.counts(); resumes != 0 || deletes != 1 {
		t.Fatalf("resumes %d, deletes %d", resumes, deletes)
	}
	if _, err := manager.store.Get(ctx, provider.Name(), "workspace-1", "task-1"); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("session after retirement: %v", err)
	}
}

func TestShorteningAPausedLeaseKeepsItPaused(t *testing.T) {
	manager, provider := pausingSandbox(t, &memTaskFiles{files: map[string]string{}})
	ctx := context.Background()
	if _, err := manager.ReapExpired(ctx, time.Now().Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}

	if err := manager.ShortenLease(ctx, "workspace-1", "task-1", 0); err != nil {
		t.Fatal(err)
	}
	if session := storedSession(t, manager); !session.Paused || session.ExpiresAt.After(time.Now()) {
		t.Fatalf("session paused=%v until %v", session.Paused, session.ExpiresAt)
	}
	if n, err := manager.ReapExpired(ctx, time.Now().Add(time.Second)); err != nil || n != 1 {
		t.Fatalf("reaped %d (%v)", n, err)
	}
	if _, resumes, deletes, _ := provider.counts(); resumes != 0 || deletes != 1 {
		t.Fatalf("resumes %d, deletes %d", resumes, deletes)
	}
}

func TestWithPauseOffTheReaperDeletesAsBefore(t *testing.T) {
	manager, fake := newTestManager(t)
	provider := &pausingProvider{fakeExternalProvider: fake}
	manager.provider = provider
	manager.SetTaskFileStore(&memTaskFiles{files: map[string]string{}}, nil)
	if err := manager.SetPauseTTL(0); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.ExecuteSandbox(context.Background(), limitedRequest); err != nil {
		t.Fatal(err)
	}

	if n, err := manager.ReapExpired(context.Background(), time.Now().Add(2*time.Minute)); err != nil || n != 1 {
		t.Fatalf("reaped %d (%v)", n, err)
	}
	if pauses, _, deletes, _ := provider.counts(); pauses != 0 || deletes != 1 {
		t.Fatalf("pauses %d, deletes %d", pauses, deletes)
	}
}

func TestPauseNeedsAProviderThatCanPause(t *testing.T) {
	manager, _ := newTestManager(t)
	if err := manager.SetPauseTTL(time.Hour); err == nil {
		t.Fatal("pause on a provider that cannot pause must refuse to start")
	}
	if err := manager.SetPauseTTL(0); err != nil {
		t.Fatalf("pause off needs nothing of the provider: %v", err)
	}
}

func TestAPausedSandboxMustOutliveNoSessionRecord(t *testing.T) {
	manager, fake := newTestManager(t)
	manager.provider = &pausingProvider{fakeExternalProvider: fake}
	if err := manager.SetPauseTTL(2 * time.Hour); err == nil {
		t.Fatal("a pause TTL past the session record TTL loses the paused sandbox")
	}
}
