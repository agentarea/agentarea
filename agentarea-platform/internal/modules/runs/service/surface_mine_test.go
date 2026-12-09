package service

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	agentsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/store"
)

// enterAll admits p into any workspace by id, under the slug slugs names.
func enterAll(slugs map[string]string, entered *[]string) EnterFunc {
	return func(_ context.Context, p authn.Principal, id string) (authn.Caller, error) {
		*entered = append(*entered, id)
		ws, err := scope.NewWorkspace(id, slugs[id])
		if err != nil {
			return authn.Caller{}, err
		}
		return authn.Caller{Principal: p, Workspace: ws}, nil
	}
}

func TestAWorkspaceReachedByFoldersOnlyIsNotRead(t *testing.T) {
	read, folder := uuid.NewString(), uuid.NewString()
	p := authn.Principal{UserID: "u1", AccessibleWorkspaces: []string{read}, FolderWorkspaces: []string{folder}}
	var entered []string
	callers, err := readableWorkspaces(context.Background(), slog.Default(), p, "", enterAll(map[string]string{read: "acme"}, &entered))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(entered, []string{read}) || len(callers) != 1 || callers[0].Workspace.Slug() != "acme" {
		t.Fatalf("entered %v, callers %v", entered, callers)
	}
}

func TestAWorkspaceThatRefusesEntryFailsTheWholeRead(t *testing.T) {
	p := authn.Principal{UserID: "u1", AccessibleWorkspaces: []string{uuid.NewString()}}
	refused := errors.New("refused")
	_, err := readableWorkspaces(context.Background(), slog.Default(), p, "", func(context.Context, authn.Principal, string) (authn.Caller, error) {
		return authn.Caller{}, refused
	})
	if !errors.Is(err, refused) {
		t.Fatalf("err = %v", err)
	}
}

// The membership graph can name a workspace the database no longer holds;
// the gate finds it unreachable, so it is not one the caller reads.
func TestAWorkspaceTheGateCannotReachIsLeftOut(t *testing.T) {
	gone, kept := uuid.NewString(), uuid.NewString()
	p := authn.Principal{UserID: "u1", AccessibleWorkspaces: []string{gone, kept}}
	callers, err := readableWorkspaces(context.Background(), slog.Default(), p, "", func(_ context.Context, p authn.Principal, id string) (authn.Caller, error) {
		if id == gone {
			return authn.Caller{}, &scope.UnreachableError{Reference: id}
		}
		ws, err := scope.NewWorkspace(id, "kept")
		if err != nil {
			return authn.Caller{}, err
		}
		return p.Enter(ws)
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(callers) != 1 || callers[0].Workspace.ID() != kept {
		t.Fatalf("callers = %+v", callers)
	}
}

func TestANamedWorkspaceIsTheOnlyOneRead(t *testing.T) {
	a, b := uuid.NewString(), uuid.NewString()
	p := authn.Principal{UserID: "u1", AccessibleWorkspaces: []string{a, b}}
	var entered []string
	callers, err := readableWorkspaces(context.Background(), slog.Default(), p, "acme", enterAll(map[string]string{"acme": "acme"}, &entered))
	if err != nil {
		t.Fatal(err)
	}
	if len(callers) != 1 || !slices.Equal(entered, []string{"acme"}) {
		t.Fatalf("entered %v, callers %d", entered, len(callers))
	}
}

func TestANamedWorkspaceTheCallerDoesNotReadIsForbidden(t *testing.T) {
	p := authn.Principal{UserID: "u1", AccessibleWorkspaces: []string{uuid.NewString()}}
	_, err := readableWorkspaces(context.Background(), slog.Default(), p, "elsewhere", func(_ context.Context, _ authn.Principal, ref string) (authn.Caller, error) {
		return authn.Caller{}, &scope.UnreachableError{Reference: ref}
	})
	var he *httpx.Error
	if !errors.As(err, &he) || he.Status != http.StatusForbidden {
		t.Fatalf("err = %#v", err)
	}
}

func TestNewestFirstOrdersByTheInnerCreatedAt(t *testing.T) {
	entry := func(id, at string) wirejson.Object {
		return wirejson.Object{{Key: "task", Value: wirejson.Object{{Key: "id", Value: id}, {Key: "created_at", Value: at}}}}
	}
	entries := []wirejson.Object{
		entry("old", "2026-12-01T10:00:00Z"),
		entry("new", "2026-12-03T10:00:00Z"),
		entry("mid-fraction", "2026-12-02T10:00:00.500000Z"),
		entry("mid", "2026-12-02T10:00:00Z"),
	}
	newestFirst(entries, "task")
	var got []string
	for _, e := range entries {
		inner, _ := e.Get("task")
		id, _ := getObj(inner, "id")
		got = append(got, id.(string))
	}
	if want := []string{"new", "mid-fraction", "mid", "old"}; !slices.Equal(got, want) {
		t.Fatalf("order %v, want %v", got, want)
	}
}

type namedAgents struct{ agentsapi.Lookup }

func (namedAgents) AgentNames(_ context.Context, _ scope.Workspace, ids []string) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range ids {
		out[id] = "agent " + id[:4]
	}
	return out, nil
}

// seedWorkspace makes a workspace with a task per status, created an hour apart from base.
func seedWorkspace(t *testing.T, d db.Database, slug string, base time.Time, statuses ...string) (string, []string) {
	t.Helper()
	id := uuid.NewString()
	ws, err := scope.NewWorkspace(id, slug)
	if err != nil {
		t.Fatal(err)
	}
	var tasks []string
	err = d.Write(context.Background(), ws, func(ctx context.Context, s db.Session) error {
		if _, err := s.Q().Exec(ctx, `INSERT INTO workspaces (id, name, owner_user_id, slug) VALUES ($1, 'W', 'owner', $2)`, id, slug); err != nil {
			return err
		}
		agent := uuid.NewString()
		for i, status := range statuses {
			task := uuid.NewString()
			tasks = append(tasks, task)
			at := base.Add(time.Duration(i) * time.Hour)
			if err := (store.Runs{}).CreateTask(ctx, s, store.NewTask{ID: task, AgentID: agent, Description: status, Status: status, CreatedBy: "u1"}, at); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return id, tasks
}

func taskIDs(t *testing.T, entries []wirejson.Object) (ids, slugs []string) {
	t.Helper()
	for _, e := range entries {
		inner, _ := e.Get("task")
		id, _ := getObj(inner, "id")
		slug, _ := e.Get("workspace_slug")
		ids = append(ids, id.(string))
		slugs = append(slugs, slug.(string))
	}
	return ids, slugs
}

func TestMyTasksMergesTheWorkspacesNewestFirstUpToTheLimit(t *testing.T) {
	d := openDB(t)
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	acmeSlug, globexSlug, hiddenSlug := "acme-"+uuid.NewString()[:8], "globex-"+uuid.NewString()[:8], "hidden-"+uuid.NewString()[:8]
	acme, acmeTasks := seedWorkspace(t, d, acmeSlug, base, "running", "completed")
	globex, globexTasks := seedWorkspace(t, d, globexSlug, base.Add(30*time.Minute), "failed", "running")
	hidden, _ := seedWorkspace(t, d, hiddenSlug, base.Add(5*time.Hour), "running")
	s := NewSurface(SurfaceDeps{DB: d, Agents: namedAgents{}, AppURL: "http://app", Log: quiet(), Now: fixedNow})
	p := authn.Principal{UserID: "u1", AccessibleWorkspaces: []string{acme, globex}, FolderWorkspaces: []string{hidden}}
	var entered []string
	enter := enterAll(map[string]string{acme: acmeSlug, globex: globexSlug, hidden: hiddenSlug}, &entered)

	all, err := s.MyTasks(context.Background(), p, enter, "", TaskQuery{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	ids, slugs := taskIDs(t, all)
	wantIDs := []string{globexTasks[1], acmeTasks[1], globexTasks[0], acmeTasks[0]}
	if !slices.Equal(ids, wantIDs) || !slices.Equal(slugs, []string{globexSlug, acmeSlug, globexSlug, acmeSlug}) {
		t.Fatalf("ids %v slugs %v, want %v", ids, slugs, wantIDs)
	}

	top, err := s.MyTasks(context.Background(), p, enter, "", TaskQuery{Limit: 2, Statuses: []string{"running", "failed"}})
	if err != nil {
		t.Fatal(err)
	}
	if ids, _ := taskIDs(t, top); !slices.Equal(ids, []string{globexTasks[1], globexTasks[0]}) {
		t.Fatalf("limited ids %v", ids)
	}
	one, err := s.MyTasks(context.Background(), p, enter, acme, TaskQuery{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	if ids, _ := taskIDs(t, one); !slices.Equal(ids, []string{acmeTasks[1], acmeTasks[0]}) {
		t.Fatalf("one workspace's ids %v", ids)
	}
}

func TestMyInboxListsWhatWaitsOnAPersonInEveryWorkspace(t *testing.T) {
	d := openDB(t)
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	acmeSlug, globexSlug := "acme-"+uuid.NewString()[:8], "globex-"+uuid.NewString()[:8]
	acme, acmeTasks := seedWorkspace(t, d, acmeSlug, base, "waiting_for_input", "running")
	globex, globexTasks := seedWorkspace(t, d, globexSlug, base.Add(30*time.Minute), "blocked")
	s := NewSurface(SurfaceDeps{DB: d, Agents: namedAgents{}, AppURL: "http://app", Log: quiet(), Now: fixedNow})
	p := authn.Principal{UserID: "u1", AccessibleWorkspaces: []string{acme, globex}}
	var entered []string

	inbox, err := s.MyInbox(context.Background(), p, enterAll(map[string]string{acme: acmeSlug, globex: globexSlug}, &entered), "", 200)
	if err != nil {
		t.Fatal(err)
	}
	tasks, _ := inbox.Get("tasks")
	ids, slugs := taskIDs(t, tasks.([]wirejson.Object))
	if !slices.Equal(ids, []string{globexTasks[0], acmeTasks[0]}) || !slices.Equal(slugs, []string{globexSlug, acmeSlug}) {
		t.Fatalf("ids %v slugs %v", ids, slugs)
	}
	calls, _ := inbox.Get("tool_calls")
	if n := len(calls.([]wirejson.Object)); n != 0 {
		t.Fatalf("%d tool calls", n)
	}
}
