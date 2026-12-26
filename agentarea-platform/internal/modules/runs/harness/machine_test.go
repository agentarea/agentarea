package harness

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/coder/websocket"
)

const (
	machineKey = "aa_machine"
	clientID   = "c1"
)

func mustURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

type upload struct {
	path, auth, body string
}

// fakeAPI is the platform's API as uploads see it.
type fakeAPI struct {
	mu      sync.Mutex
	uploads []upload
}

func (a *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	a.mu.Lock()
	a.uploads = append(a.uploads, upload{r.Method + " " + r.URL.Path, r.Header.Get("Authorization"), string(b)})
	a.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func (a *fakeAPI) uploaded() []upload {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]upload{}, a.uploads...)
}

type platform struct {
	t    *testing.T
	m    *Machine
	srv  *httptest.Server
	api  *fakeAPI
	root string
}

// newPlatform is a machine started with cfg and a fake control plane that dials it.
func newPlatform(t *testing.T, cfg Config) *platform {
	t.Helper()
	api := &fakeAPI{}
	apiSrv := httptest.NewServer(api)
	cfg.API = mustURL(t, apiSrv.URL)
	cfg.Key = machineKey
	if cfg.Root == "" {
		cfg.Root = t.TempDir()
	}
	cfg.Log = quiet()
	m, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.Serve(w, r, r.URL.Query().Get("client"), r.URL.Query().Get("kind"))
	}))
	t.Cleanup(func() {
		if err := m.Close(); err != nil {
			t.Error(err)
		}
		srv.Close()
		apiSrv.Close()
	})
	return &platform{t: t, m: m, srv: srv, api: api, root: cfg.Root}
}

func (p *platform) dial(kind string) (*websocket.Conn, *http.Response, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	u := "ws" + strings.TrimPrefix(p.srv.URL, "http") + "/?client=" + clientID + "&kind=" + kind
	ws, res, err := websocket.Dial(ctx, u, nil)
	if err == nil {
		p.t.Cleanup(func() { _ = ws.CloseNow() })
	}
	return ws, res, err
}

func (p *platform) connect(kind string) *websocket.Conn {
	p.t.Helper()
	ws, _, err := p.dial(kind)
	if err != nil {
		p.t.Fatal(err)
	}
	return ws
}

func send(t *testing.T, ws *websocket.Conn, frame map[string]any) {
	t.Helper()
	b, err := json.Marshal(frame)
	if err != nil {
		t.Fatal(err)
	}
	if err := ws.Write(context.Background(), websocket.MessageText, b); err != nil {
		t.Fatal(err)
	}
}

func next(t *testing.T, ws *websocket.Conn) map[string]any {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_, b, err := ws.Read(ctx)
	if err != nil {
		t.Fatalf("reading a frame: %v", err)
	}
	return decoded(t, string(b))
}

// until reads frames up to the first that matches, and returns them all.
func until(t *testing.T, ws *websocket.Conn, match func(map[string]any) bool) []map[string]any {
	t.Helper()
	var frames []map[string]any
	for {
		f := next(t, ws)
		frames = append(frames, f)
		if match(f) {
			return frames
		}
	}
}

func typed(typ string) func(map[string]any) bool {
	return func(f map[string]any) bool { return f["type"] == typ }
}

func eventOf(kind, id string) func(map[string]any) bool {
	return func(f map[string]any) bool {
		e := obj(f["event"])
		return f["type"] == "turn.event" && e["kind"] == kind && e["id"] == id
	}
}

func welcome(t *testing.T, ws *websocket.Conn, turns ...string) {
	t.Helper()
	if turns == nil {
		turns = []string{}
	}
	send(t, ws, map[string]any{"type": "welcome", "client_id": clientID, "workspace": "acme", "kind": "x",
		"turns": turns, "ping_seconds": 10, "lease_seconds": 30})
}

func assignTurn(turnID, taskID, message string, sandbox bool) map[string]any {
	return map[string]any{"type": "turn.assign", "turn_id": turnID, "task_id": taskID,
		"agent_id": "11111111-1111-4111-8111-111111111111", "iteration": 1, "message": message, "session_id": nil,
		"requested_by": "u1", "actor": map[string]any{"type": "user", "id": "u1"}, "model": nil, "reasoning_effort": nil,
		"instructions": "Be brief", "allow_domains": []string{}, "sandbox": sandbox, "token": "turn-token",
		"mcp_path": "/mcp/clients/" + clientID}
}

func TestServeRunsACodexTurnAndUploadsItsFiles(t *testing.T) {
	onPath(t)
	login := t.TempDir()
	if err := os.WriteFile(filepath.Join(login, "models_cache.json"), []byte(`{"models":[
		{"slug":"gpt-6","visibility":"list","supported_reasoning_levels":[{"effort":"low"},{"effort":"high"}],"default_reasoning_level":"low"},
		{"slug":"gpt-hidden","visibility":"hide"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	p := newPlatform(t, Config{Harnesses: []string{"codex"}, LoginFrom: login, AllowUnsandboxed: true})
	ws := p.connect("codex")
	sameJSON(t, next(t, ws), `{"type":"hello","capacity":1,"version":"runner/2","turns":[],
		"models":[{"name":"gpt-6","reasoning_levels":["low","high"],"default_reasoning":"low"}],"default_model":"gpt-6"}`)
	welcome(t, ws)

	send(t, ws, with(assignTurn("bad-turn", "../../etc", "hi", false), "task_id", "../../etc"))
	bad := next(t, ws)
	if bad["type"] != "turn.finished" || bad["status"] != "failed" || !strings.Contains(text(bad["error"]), "task_id") {
		t.Fatalf("a bad turn: %v", bad)
	}

	turnID, taskID := "a3f1c2d4-0000-4000-8000-000000000001", "a3f1c2d4-0000-4000-8000-000000000002"
	send(t, ws, assignTurn(turnID, taskID, "list the files", false))
	frames := until(t, ws, typed("turn.finished"))
	var kinds []string
	var seq float64
	for _, f := range frames {
		if f["turn_id"] != turnID {
			t.Fatalf("a frame of another turn: %v", f)
		}
		switch f["type"] {
		case "turn.started":
			if f["session_id"] != "th1" {
				t.Fatalf("started %v", f)
			}
		case "turn.event":
			if s := f["seq"].(float64); s != seq+1 {
				t.Fatalf("seq %v after %v", s, seq)
			}
			seq = f["seq"].(float64)
			kinds = append(kinds, text(obj(f["event"])["kind"]))
		}
	}
	if !slices.Equal(kinds, []string{"tool.call", "tool.progress", "tool.result", "message"}) {
		t.Fatalf("events %v", kinds)
	}
	planOfFrame(t, frames[len(frames)-1], `[{"window_minutes":300,"used_percent":12,"resets_at":1798263212},
		{"window_minutes":10080,"used_percent":40,"resets_at":1798850012}]`)
	sameJSON(t, frames[len(frames)-1], `{"type":"turn.finished","turn_id":"`+turnID+`","status":"completed","response":"Done",
		"error":null,"session_id":"th1"}`)

	ups := p.api.uploaded()
	if len(ups) != 1 || ups[0].path != "PUT /v1/runner/tasks/"+taskID+"/files/out.txt" ||
		ups[0].auth != "Bearer "+machineKey || ups[0].body != "made by codex" {
		t.Fatalf("uploads %+v", ups)
	}
	thread := decoded(t, readFile(t, filepath.Join(p.root, "tasks", taskID, ".thread.json")))
	mcp := obj(obj(obj(thread["config"])["mcp_servers"])["agentarea"])
	if thread["approvalPolicy"] != "never" || thread["sandbox"] != "danger-full-access" ||
		!strings.Contains(thread["developerInstructions"].(string), "Be brief") ||
		!strings.HasSuffix(text(mcp["url"]), "/tasks/"+taskID+"/mcp") || mcp["required"] != true {
		t.Fatalf("thread params %v", thread)
	}
	home := filepath.Join(p.root, "profiles", "u1", "codex")
	if config := readFile(t, filepath.Join(home, "config.toml")); strings.Contains(config, "permissions") {
		t.Fatalf("an unconfined turn's config: %s", config)
	}
	if target, err := os.Readlink(filepath.Join(home, "auth.json")); err != nil || target != filepath.Join(login, "auth.json") {
		t.Fatalf("auth.json: %q %v", target, err)
	}
}

func TestASandboxedCodexTurnFailsWithoutTheManagedNetworkProxy(t *testing.T) {
	onPath(t)
	p := newPlatform(t, Config{Harnesses: []string{"codex"}})
	p.m.requirementsFile = filepath.Join(t.TempDir(), "requirements.toml")
	ws := p.connect("codex")
	next(t, ws)
	welcome(t, ws)
	turnID := "a3f1c2d4-0000-4000-8000-000000000011"
	send(t, ws, assignTurn(turnID, "a3f1c2d4-0000-4000-8000-000000000012", "hi", true))
	f := until(t, ws, typed("turn.finished"))
	last := f[len(f)-1]
	if last["status"] != "failed" || !strings.Contains(text(last["error"]), "managed network proxy") {
		t.Fatalf("finished %v", last)
	}
}

func TestAnUnsandboxedTurnIsRefusedUnlessTheMachineAllowsIt(t *testing.T) {
	onPath(t)
	p := newPlatform(t, Config{Harnesses: []string{"codex"}})
	ws := p.connect("codex")
	next(t, ws)
	welcome(t, ws)
	send(t, ws, assignTurn("a3f1c2d4-0000-4000-8000-000000000041", "a3f1c2d4-0000-4000-8000-000000000042", "hi", false))
	f := until(t, ws, typed("turn.finished"))
	last := f[len(f)-1]
	if last["status"] != "failed" || text(last["error"]) != unsandboxedRefused {
		t.Fatalf("finished %v", last)
	}
	if !strings.Contains(unsandboxedRefused, "--allow-unsandboxed") {
		t.Fatalf("the refusal does not say how to allow it: %s", unsandboxedRefused)
	}
}

// Only Codex jails a CLI's commands: another CLI's turn has the machine user's full access
// whatever the client's sandbox says.
func TestACLIWithoutACommandJailIsRefusedUnlessTheMachineAllowsIt(t *testing.T) {
	onPath(t)
	p := newPlatform(t, Config{Harnesses: []string{"claude"}})
	ws := p.connect("claude")
	next(t, ws)
	welcome(t, ws)
	send(t, ws, assignTurn("a3f1c2d4-0000-4000-8000-000000000051", "a3f1c2d4-0000-4000-8000-000000000052", "hi", true))
	f := until(t, ws, typed("turn.finished"))
	last := f[len(f)-1]
	if last["status"] != "failed" || text(last["error"]) != unjailedRefused || !strings.Contains(unjailedRefused, "--allow-unsandboxed") {
		t.Fatalf("finished %v", last)
	}
}

// What a turn left running may swap a listed file for a link while others upload: the machine,
// which is not sandboxed, must not follow it out of the task folder.
func TestAFileSwappedForALinkDuringTheUploadIsNotFollowed(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(secret, []byte("machine key"), 0o600); err != nil {
		t.Fatal(err)
	}
	cwd := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt", "c.txt", "d.txt"} {
		if err := os.WriteFile(filepath.Join(cwd, name), []byte("made here"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		if len(got) == 0 {
			b, c := filepath.Join(cwd, "b.txt"), filepath.Join(cwd, "c.txt")
			if err := errors.Join(os.Remove(b), os.Symlink(secret, b), os.Remove(c), syscall.Mkfifo(c, 0o600)); err != nil {
				t.Error(err)
			}
		}
		got[filepath.Base(r.URL.Path)] = string(b)
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := uploadTaskFiles(ctx, srv.Client(), mustURL(t, srv.URL), machineKey, "task-1", cwd, quiet()); err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"a.txt": "made here", "d.txt": "made here"}; !maps.Equal(got, want) {
		t.Fatalf("uploaded %v, want %v", got, want)
	}
}

// planOfFrame checks the plan usage a turn's end carries and takes it off the frame.
func planOfFrame(t *testing.T, frame map[string]any, windows string) {
	t.Helper()
	plan := obj(frame["plan_usage"])
	delete(frame, "plan_usage")
	got, err := json.Marshal(plan["windows"])
	if err != nil {
		t.Fatal(err)
	}
	var g, w any
	if err := errors.Join(json.Unmarshal(got, &g), json.Unmarshal([]byte(windows), &w)); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(g, w) {
		t.Fatalf("plan windows %s", got)
	}
	if read, _ := plan["read_at"].(float64); time.Since(time.Unix(int64(read), 0)) > time.Minute {
		t.Fatalf("the plan was read at %v", plan["read_at"])
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// approveFirst runs a claude turn up to its first tool's approval, decides it, and returns the tool's result.
func approveFirst(t *testing.T, ws *websocket.Conn, turnID string, approved bool) map[string]any {
	t.Helper()
	frames := until(t, ws, typed("approval.request"))
	if frames[0]["type"] != "turn.started" || frames[0]["session_id"] != "sess-1" {
		t.Fatalf("first frame %v", frames[0])
	}
	ask := frames[len(frames)-1]
	if ask["item_id"] != "tu1" || ask["tool_name"] != "Bash" || ask["kind"] != "tool" {
		t.Fatalf("ask %v", ask)
	}
	send(t, ws, map[string]any{"type": "approval.decision", "turn_id": turnID, "request_id": ask["request_id"], "approved": approved})
	frames = until(t, ws, eventOf("tool.result", "tu1"))
	for _, f := range frames {
		if obj(f["event"])["id"] == "ghost" {
			t.Fatalf("a result of a call the turn never made went up: %v", f)
		}
	}
	return obj(frames[len(frames)-1]["event"])
}

func TestASecondSocketForTheClientTakesOverItsRunningTurnAndItsQueuedEnd(t *testing.T) {
	onPath(t)
	p := newPlatform(t, Config{Harnesses: []string{"claude"}, AllowUnsandboxed: true})
	first := p.connect("claude")
	sameJSON(t, next(t, first), `{"type":"hello","capacity":1,"version":"runner/2","turns":[]}`)
	welcome(t, first)
	turnID, taskID := "a3f1c2d4-0000-4000-8000-000000000021", "a3f1c2d4-0000-4000-8000-000000000022"
	send(t, first, assignTurn(turnID, taskID, "wait for me", true))
	if result := approveFirst(t, first, turnID, true); result["output"] != "allow" || result["success"] != true {
		t.Fatalf("approved result %v", result)
	}
	until(t, first, eventOf("tool.call", "tu2"))

	second := p.connect("claude")
	sameJSON(t, next(t, second), `{"type":"hello","capacity":1,"version":"runner/2","turns":["`+turnID+`"]}`)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for {
		if _, _, err := first.Read(ctx); err != nil {
			break
		}
	}

	if err := os.WriteFile(filepath.Join(p.root, "tasks", taskID, "release"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	p.m.mu.Lock()
	r := p.m.runners[clientID]
	p.m.mu.Unlock()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		r.mu.Lock()
		queued := len(r.outbox)
		r.mu.Unlock()
		if queued > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the turn's end was not queued while the socket was not welcomed")
		}
	}
	welcome(t, second, turnID)
	end := next(t, second)
	planOfFrame(t, end, `[{"window_minutes":300,"used_percent":56,"resets_at":1798248600},
		{"window_minutes":10080,"used_percent":37,"resets_at":1798315200}]`)
	sameJSON(t, end, `{"type":"turn.finished","turn_id":"`+turnID+`","status":"completed","response":"Done",
		"error":null,"session_id":"sess-1"}`)
	ups := p.api.uploaded()
	if !slices.ContainsFunc(ups, func(u upload) bool { return strings.HasSuffix(u.path, "/files/out.txt") && u.body == "made by claude" }) {
		t.Fatalf("uploads %+v", ups)
	}
}

func TestACancelledClaudeTurnClosesTheCallsItCutShort(t *testing.T) {
	onPath(t)
	p := newPlatform(t, Config{Harnesses: []string{"claude"}, AllowUnsandboxed: true})
	ws := p.connect("claude")
	next(t, ws)
	welcome(t, ws)
	turnID := "a3f1c2d4-0000-4000-8000-000000000031"
	send(t, ws, assignTurn(turnID, "a3f1c2d4-0000-4000-8000-000000000032", "wait", true))
	if result := approveFirst(t, ws, turnID, false); result["output"] != "deny" {
		t.Fatalf("denied result %v", result)
	}
	until(t, ws, eventOf("tool.call", "tu2"))

	send(t, ws, map[string]any{"type": "turn.steer", "turn_id": turnID, "message_id": "msg-1", "text": "faster"})
	sameJSON(t, next(t, ws), `{"type":"steer.rejected","turn_id":"`+turnID+`","message_id":"msg-1"}`)
	send(t, ws, map[string]any{"type": "turn.steer", "turn_id": "a3f1c2d4-0000-4000-8000-000000000039", "message_id": "msg-2", "text": "?"})
	sameJSON(t, next(t, ws), `{"type":"steer.rejected","turn_id":"a3f1c2d4-0000-4000-8000-000000000039","message_id":"msg-2"}`)

	send(t, ws, map[string]any{"type": "turn.cancel", "turn_id": turnID})
	frames := until(t, ws, typed("turn.finished"))
	if len(frames) < 2 {
		t.Fatalf("frames %v", frames)
	}
	closed := obj(frames[len(frames)-2]["event"])
	if closed["id"] != "tu2" || closed["output"] != stoppedToolOutput || closed["success"] != false {
		t.Fatalf("the cut-short call %v", closed)
	}
	if last := frames[len(frames)-1]; last["status"] != "interrupted" || last["session_id"] != "sess-1" {
		t.Fatalf("finished %v", last)
	}
}

func TestTheMachineRefusesAKindItDoesNotRun(t *testing.T) {
	agent := fakeCLI(t, t.TempDir(), "agent", "acp")
	p := newPlatform(t, Config{Harnesses: []string{"claude", "acp"}, ACPCommand: []string{agent}, AllowUnsandboxed: true})
	if _, res, err := p.dial("gemini"); err == nil || res == nil || res.StatusCode != http.StatusConflict {
		t.Fatalf("a gemini socket: %v %v", res, err)
	}
	ws := p.connect("acp")
	sameJSON(t, next(t, ws), `{"type":"hello","capacity":1,"version":"runner/2","turns":[],
		"models":[{"name":"opencode/a-free","reasoning_levels":[],"default_reasoning":null},
		{"name":"openrouter/b","reasoning_levels":[],"default_reasoning":null}],"default_model":"opencode/a-free"}`)
	if _, res, err := p.dial("claude"); err == nil || res == nil || res.StatusCode != http.StatusConflict {
		t.Fatalf("the client's socket of another kind: %v %v", res, err)
	}
}

func TestTheRelayForwardsTheCLIsMCPExchangeWithTheTurnsToken(t *testing.T) {
	type seen struct{ path, auth, session, secret, body string }
	got := make(chan seen, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		got <- seen{r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("Mcp-Session-Id"), r.Header.Get("X-Secret"), string(b)}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Mcp-Session-Id", "s2")
		w.Header().Set("X-Other", "no")
		w.WriteHeader(http.StatusAccepted)
		if _, err := io.WriteString(w, "data: hi\n\n"); err != nil {
			t.Error(err)
		}
	}))
	defer upstream.Close()
	turn := &turnAssign{TaskID: "task-1", Token: "turn-token", MCPPath: "/mcp/clients/c1"}
	relay, err := newRelay(mustURL(t, upstream.URL+"/base"), func(task string) *turnAssign {
		if task == "task-1" {
			return turn
		}
		return nil
	}, quiet())
	if err != nil {
		t.Fatal(err)
	}
	if err := relay.listen(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := relay.close(); err != nil {
			t.Error(err)
		}
	}()

	req, err := http.NewRequest(http.MethodPost, relay.url("task-1"), strings.NewReader(`{"x":1}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer cli")
	req.Header.Set("Mcp-Session-Id", "s1")
	req.Header.Set("X-Secret", "1")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(res.Body)
	if err := res.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if s := <-got; s != (seen{"/base/mcp/clients/c1", "Bearer turn-token", "s1", "", `{"x":1}`}) {
		t.Fatalf("upstream saw %+v", s)
	}
	if res.StatusCode != http.StatusAccepted || res.Header.Get("Mcp-Session-Id") != "s2" || res.Header.Get("X-Other") != "" ||
		res.Header.Get("Content-Type") != "text/event-stream" || string(b) != "data: hi\n\n" {
		t.Fatalf("answer %d %v %q", res.StatusCode, res.Header, b)
	}

	secret := relay.secretFor("task-1")
	wrong := strings.Replace(relay.url("task-1"), secret, strings.Repeat("0", len(secret)), 1)
	if code := status(t, wrong); code != http.StatusNotFound {
		t.Fatalf("a wrong secret: %d", code)
	}
	if code := status(t, relay.url("task-2")); code != http.StatusForbidden {
		t.Fatalf("a task without a turn: %d", code)
	}
	turn2 := *turn
	turn2.TaskID, turn2.MCPPath = "task-2", "/mcp/clients/c2"
	relay.turnOf = func(task string) *turnAssign {
		return map[string]*turnAssign{"task-1": turn, "task-2": &turn2}[task]
	}
	another := strings.Replace(relay.url("task-1"), "/tasks/task-1/", "/tasks/task-2/", 1)
	if code := status(t, another); code != http.StatusNotFound {
		t.Fatalf("one task's address opened another task's turn, of another client: %d", code)
	}
}

func status(t *testing.T, u string) int {
	t.Helper()
	res, err := http.Post(u, "application/json", strings.NewReader("{}")) //nolint:noctx // a test's local request
	if err != nil {
		t.Fatal(err)
	}
	if err := res.Body.Close(); err != nil {
		t.Fatal(err)
	}
	return res.StatusCode
}

func TestUploadsSkipToolingFoldersDotFilesAndFilesTooLarge(t *testing.T) {
	cwd := t.TempDir()
	for name, content := range map[string]string{
		"a.txt": "a", "sub dir/b.txt": "b", ".hidden": "h", "node_modules/x.js": "x", "__pycache__/y.pyc": "y",
	} {
		path := filepath.Join(cwd, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	big, err := os.Create(filepath.Join(cwd, "big.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if err := big.Truncate(maxUploadBytes + 1); err != nil {
		t.Fatal(err)
	}
	if err := big.Close(); err != nil {
		t.Fatal(err)
	}
	api := &fakeAPI{}
	srv := httptest.NewServer(api)
	defer srv.Close()
	if err := uploadTaskFiles(context.Background(), srv.Client(), mustURL(t, srv.URL), machineKey, "task-1", cwd, quiet()); err != nil {
		t.Fatal(err)
	}
	ups := api.uploaded()
	var paths []string
	for _, u := range ups {
		paths = append(paths, u.path)
		if u.auth != "Bearer "+machineKey {
			t.Fatalf("upload %+v", u)
		}
	}
	if !slices.Equal(paths, []string{"PUT /v1/runner/tasks/task-1/files/a.txt", "PUT /v1/runner/tasks/task-1/files/sub dir/b.txt"}) {
		t.Fatalf("uploaded %v", paths)
	}
}

func TestCodexReportsTheModelsItsLoginLists(t *testing.T) {
	if report, err := codexRunnerReport(""); report != nil || err != nil {
		t.Fatalf("no login: %v %v", report, err)
	}
	if report, err := codexRunnerReport(t.TempDir()); report != nil || err != nil {
		t.Fatalf("no cache: %v %v", report, err)
	}
	login := t.TempDir()
	if err := os.WriteFile(filepath.Join(login, "models_cache.json"), []byte(`[{"slug":"a","visibility":"list"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	report, err := codexRunnerReport(login)
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, report, `{"models":[{"name":"a","reasoning_levels":[],"default_reasoning":null}],"default_model":"a"}`)
}

func TestSetupWritesAsRootWithoutSudoAndAsksForSudoOtherwise(t *testing.T) {
	if got := asRoot(0, "tee", "-a", "/etc/x").Args; !slices.Equal(got, []string{"tee", "-a", "/etc/x"}) {
		t.Fatalf("as root %v", got)
	}
	if got := asRoot(501, "tee", "-a", "/etc/x").Args; !slices.Equal(got, []string{"sudo", "tee", "-a", "/etc/x"}) {
		t.Fatalf("as a person %v", got)
	}
	if !strings.Contains(requirementsMissing, "agentarea dataplane --setup-codex") {
		t.Fatalf("the warning names a command that does not exist: %s", requirementsMissing)
	}
}
