package harness

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func decoded(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("%s: %v", s, err)
	}
	return m
}

// sameJSON compares got and want as the JSON they send.
func sameJSON(t *testing.T, got any, want string) {
	t.Helper()
	g, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var gv, wv any
	if err := json.Unmarshal(g, &gv); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(want), &wv); err != nil {
		t.Fatalf("want %s: %v", want, err)
	}
	gn, _ := json.Marshal(gv)
	wn, _ := json.Marshal(wv)
	if string(gn) != string(wn) {
		t.Fatalf("got  %s\nwant %s", gn, wn)
	}
}

func TestCodexItemsBecomeTheTurnEventsThePlatformKeeps(t *testing.T) {
	changes := map[string]any{}
	sameJSON(t, codexEvents("item/agentMessage/delta", decoded(t, `{"itemId":"msg_1","delta":"Hel"}`), "", changes),
		`[{"kind":"message.delta","item_id":"msg_1","text":"Hel"}]`)
	sameJSON(t, codexEvents("item/started", decoded(t, `{"item":{"type":"commandExecution","id":"exec-1",
		"command":"/bin/bash -lc 'ls -la'","commandActions":[{"type":"listFiles","command":"ls -la"}]}}`), "", changes),
		`[{"kind":"tool.call","id":"exec-1","name":"shell","arguments":{"command":"ls -la"}}]`)
	sameJSON(t, codexEvents("item/completed", decoded(t, `{"item":{"type":"commandExecution","id":"exec-1",
		"status":"failed","aggregatedOutput":"nope","exitCode":2}}`), "", changes),
		`[{"kind":"tool.result","id":"exec-1","name":"shell","output":"nope","success":false,"exit_code":2}]`)
	sameJSON(t, codexEvents("item/completed", decoded(t, `{"item":{"type":"agentMessage","id":"msg_1","text":"Hello"}}`), "gpt-6-luna", changes),
		`[{"kind":"message","item_id":"msg_1","text":"Hello","model":"gpt-6-luna"}]`)
	if got := codexEvents("turn/diff/updated", decoded(t, `{"diff":""}`), "", changes); len(got) != 0 {
		t.Fatalf("turn/diff/updated added %v", got)
	}
}

func TestACodexFileChangeKeepsItsPathsForTheApprovalThatNamesNone(t *testing.T) {
	changes := map[string]any{}
	codexEvents("item/started", decoded(t, `{"item":{"type":"fileChange","id":"patch-1",
		"changes":[{"path":"a.md","kind":{"type":"add"},"diff":"+x"}]}}`), "", changes)
	sameJSON(t, changes["patch-1"], `[{"path":"a.md","kind":{"type":"add"},"diff":"+x"}]`)
}

type trackedMessage struct{ current string }

func (s *trackedMessage) currentMessage(id string) string {
	if id != "" {
		s.current = id
	}
	return s.current
}

func TestClaudeDeltasBelongToTheMessageThatStartedThem(t *testing.T) {
	stream := &trackedMessage{}
	if got := claudeEvents(decoded(t, `{"type":"stream_event","event":{"type":"message_start","message":{"id":"m1"}}}`), stream); len(got) != 0 {
		t.Fatalf("message_start added %v", got)
	}
	sameJSON(t, claudeEvents(decoded(t, `{"type":"stream_event","event":{"type":"content_block_delta",
		"delta":{"type":"text_delta","text":"Hi"}}}`), stream),
		`[{"kind":"message.delta","item_id":"m1","text":"Hi"}]`)
	sameJSON(t, claudeEvents(decoded(t, `{"type":"assistant","message":{"id":"m1","content":[
		{"type":"text","text":"Hi there"},{"type":"tool_use","id":"tu1","name":"Bash","input":{"command":"ls"}}]}}`), stream),
		`[{"kind":"message","item_id":"m1","text":"Hi there"},{"kind":"tool.call","id":"tu1","name":"Bash","arguments":{"command":"ls"}}]`)
}

func TestOnlyRequirementsThatTurnTheManagedNetworkProxyOnLetAHostBeApproved(t *testing.T) {
	cases := map[string]bool{
		"[network_proxy]\nenabled = true\n": true,
		"allowed_approval_policies = [\"on-request\"]\n\n[network_proxy]\nallow_local_binding = false\nenabled = true\n\n[rules]\nx = 1\n": true,
		"":                                   false,
		"[network_proxy]\nenabled = false\n": false,
		"[network_proxy]\n\n[rules]\nenabled = true\n": false,
	}
	for requirements, want := range cases {
		if got := managesNetwork(requirements); got != want {
			t.Errorf("managesNetwork(%q) = %v, want %v", requirements, got, want)
		}
	}
}

func TestASandboxedConfigProxiesEveryHostSoOneOffTheListCanBeAskedFor(t *testing.T) {
	cfg := &Config{Root: "/data", LoginFrom: "/login"}
	config, err := codexConfig(cfg, "/data/profiles/u/codex", []string{"pypi.org"}, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`\.network\]\nenabled = true\n`, `"pypi\.org" = "allow"`, `"/data" = "deny"`, `"/login" = "deny"`,
		`"/data/profiles/u/codex/tmp" = "write"`, `(?m)^apps = false$`} {
		if !regexp.MustCompile(want).MatchString(config) {
			t.Errorf("config does not match %s:\n%s", want, config)
		}
	}
	empty, err := codexConfig(cfg, "/data/profiles/u/codex", nil, true)
	if err != nil || !strings.Contains(empty, "enabled = true") {
		t.Fatalf("a config without client domains: %v\n%s", err, empty)
	}
	unconfined, err := codexConfig(cfg, "/data/profiles/u/codex", []string{"pypi.org"}, false)
	if err != nil || strings.Contains(unconfined, "permissions") {
		t.Fatalf("an unconfined config: %v\n%s", err, unconfined)
	}
}

func TestATurnRunsSandboxedUnlessTheClientTurnedItOff(t *testing.T) {
	on, off := true, false
	if !sandboxed(&turnAssign{Sandbox: &on}) || !sandboxed(&turnAssign{}) || sandboxed(&turnAssign{Sandbox: &off}) {
		t.Fatal("sandbox is on unless the turn says off")
	}
}

func assignFrame() map[string]any {
	return map[string]any{
		"turn_id":       "a3f1c2d4-0000-4000-8000-000000000001",
		"task_id":       "a3f1c2d4-0000-4000-8000-000000000002",
		"agent_id":      "a3f1c2d4-0000-4000-8000-000000000003",
		"requested_by":  "a3f1c2d4-0000-4000-8000-000000000004",
		"mcp_path":      "/mcp/clients/a3f1c2d4-0000-4000-8000-000000000005",
		"allow_domains": []any{"pypi.org", "*.npmjs.org"},
	}
}

func with(frame map[string]any, key string, value any) map[string]any {
	frame[key] = value
	return frame
}

func refused(t *testing.T, frame map[string]any, want string) {
	t.Helper()
	_, err := checkedAssign(frame)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("checkedAssign: %v, want an error naming %s", err, want)
	}
}

func TestATurnWhoseIdsWouldNameFoldersOutsideTheRootIsRefused(t *testing.T) {
	if _, err := checkedAssign(assignFrame()); err != nil {
		t.Fatal(err)
	}
	refused(t, with(assignFrame(), "task_id", "../../etc"), "task_id")
	refused(t, with(assignFrame(), "requested_by", "a/b"), "requested_by")
}

func TestATurnMayReachOnlyItsClientMCPEndpointAndPlainHosts(t *testing.T) {
	refused(t, with(assignFrame(), "mcp_path", "@evil.example/mcp"), "mcp_path")
	refused(t, with(assignFrame(), "allow_domains", []any{"a.org\"\n[x]"}), "allowed domains")
}

func TestAnAPIRouteStaysOnThePlatformOrigin(t *testing.T) {
	route := func(api, path string) (string, error) {
		u, err := url.Parse(api)
		if err != nil {
			t.Fatal(err)
		}
		return apiRoute(u, path)
	}
	if got, err := route("http://localhost:8000", "/v1/runner/whoami"); err != nil || got != "http://localhost:8000/v1/runner/whoami" {
		t.Fatalf("got %q, %v", got, err)
	}
	if got, err := route("https://api.example.com/base/", "/mcp/clients/x"); err != nil || got != "https://api.example.com/base/mcp/clients/x" {
		t.Fatalf("got %q, %v", got, err)
	}
	if got, err := route("http://localhost:8000", "//evil.example/x"); err == nil {
		t.Fatalf("a route off the origin was allowed: %s", got)
	}
}

func TestClaudesFileToolsAreKeptOffTheProfilesAndLogins(t *testing.T) {
	settings, err := claudeSettings(&Config{Root: "/data", LoginFrom: "/login"})
	if err != nil {
		t.Fatal(err)
	}
	deny, _ := obj(settings["permissions"])["deny"].([]string)
	for _, want := range []string{"Read(//data/profiles/**)", "Edit(//data/profiles/**)", "Read(//login/**)"} {
		if !slices.Contains(deny, want) {
			t.Errorf("deny %v lacks %s", deny, want)
		}
	}
	for _, rule := range deny {
		if strings.Contains(rule, "/data/tasks") {
			t.Errorf("deny %v keeps claude off its own task folder", deny)
		}
	}
}

func TestAResumedThreadsNewTurnDoesNotHearTheEndOfTheStoppedTurnBeforeIt(t *testing.T) {
	stopped := &codexTurn{threadID: "th1", codexTurnID: "turn-1"}
	resumed := &codexTurn{threadID: "th1"}
	turns := []*codexTurn{stopped, resumed}
	check := func(params string, want *codexTurn) {
		t.Helper()
		if got := notifiedTurn(turns, resumed, decoded(t, params)); got != want {
			t.Fatalf("%s went to %+v, want %+v", params, got, want)
		}
	}
	check(`{"threadId":"th1","turn":{"id":"turn-1"}}`, stopped)
	check(`{"threadId":"th1","turn":{"id":"turn-2"}}`, resumed)
	resumed.codexTurnID = "turn-2"
	check(`{"threadId":"th1","turnId":"turn-2"}`, resumed)
	check(`{"threadId":"th1","turnId":"turn-9"}`, nil)
	check(`{"threadId":"th1"}`, resumed)
	check(`{"turnId":"turn-2"}`, nil)
}

func silentPeer(w io.Writer) *rpcPeer {
	return newPeer(w, "codex app-server", false, quiet(), func(string, map[string]any) {}, func(json.RawMessage, string, map[string]any) {})
}

func TestARequestTheAppServerNeverAnswersFailsInsteadOfHangingTheTurn(t *testing.T) {
	_, err := silentPeer(io.Discard).request("thread/resume", map[string]any{}, 20*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "did not answer thread/resume") {
		t.Fatalf("got %v", err)
	}
}

func TestARequestToAnAppServerThatExitedFailsAtOnce(t *testing.T) {
	peer := silentPeer(io.Discard)
	pending := make(chan error, 1)
	go func() {
		_, err := peer.request("turn/start", map[string]any{}, requestTimeout)
		pending <- err
	}()
	for {
		peer.mu.Lock()
		waiting := len(peer.waiting)
		peer.mu.Unlock()
		if waiting > 0 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	peer.failAll(errors.New("codex app-server exited with 1"))
	if err := <-pending; err == nil || !strings.Contains(err.Error(), "exited") {
		t.Fatalf("the waiting request: %v", err)
	}
	if _, err := peer.request("turn/interrupt", map[string]any{}, requestTimeout); err == nil || !strings.Contains(err.Error(), "exited") {
		t.Fatalf("a later request: %v", err)
	}
}

type brokenPipe struct{}

func (brokenPipe) Write([]byte) (int, error) { return 0, errors.New("write EPIPE") }

func TestAWritingErrorOnTheCLIStdinIsNoCrash(t *testing.T) {
	peer := silentPeer(brokenPipe{})
	peer.notify("initialized", nil)
	peer.respond(json.RawMessage(`1`), map[string]any{})
	if _, err := peer.request("turn/start", map[string]any{}, requestTimeout); err == nil || !strings.Contains(err.Error(), "EPIPE") {
		t.Fatalf("got %v", err)
	}
	peer.failAll(errors.New("gone"))
}

func TestARequestIsAnsweredAndTheCLIsOwnRequestsAndNotificationsReachTheirHandlers(t *testing.T) {
	inR, inW := io.Pipe()
	var gotMethod string
	var gotID json.RawMessage
	notified := make(chan string, 1)
	peer := newPeer(inW, "acp", true, quiet(),
		func(method string, _ map[string]any) { notified <- method },
		func(id json.RawMessage, method string, _ map[string]any) { gotID, gotMethod = id, method })
	sent := make(chan map[string]any, 1)
	go func() {
		if err := readLines(inR, func(line []byte) {
			var m map[string]any
			if json.Unmarshal(line, &m) == nil {
				sent <- m
			}
		}); err != nil {
			t.Error(err)
		}
	}()
	answer := make(chan json.RawMessage, 1)
	go func() {
		res, err := peer.request("initialize", map[string]any{}, time.Second)
		if err != nil {
			t.Error(err)
		}
		answer <- res
	}()
	m := <-sent
	if m["jsonrpc"] != "2.0" || m["method"] != "initialize" {
		t.Fatalf("sent %v", m)
	}
	peer.receive([]byte(`{"jsonrpc":"2.0","id":"x","method":"session/request_permission","params":{}}`))
	peer.receive([]byte(`{"jsonrpc":"2.0","method":"session/update","params":{}}`))
	peer.receive([]byte(`{"jsonrpc":"2.0","id":1,"result":{"ok":true}}`))
	if res := <-answer; string(res) != `{"ok":true}` {
		t.Fatalf("answer %s", res)
	}
	if gotMethod != "session/request_permission" || rpcID(gotID) != "x" || <-notified != "session/update" {
		t.Fatalf("request %s %s", gotMethod, gotID)
	}
	if err := inW.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestWhileTheSocketIsClosedOnlyATurnEndWaitsForThePlatform(t *testing.T) {
	if !queuedWhileAway(map[string]any{"type": "turn.finished", "turn_id": "t"}) {
		t.Fatal("turn.finished is not queued")
	}
	for _, typ := range []string{"turn.event", "approval.request", "steer.accepted"} {
		if queuedWhileAway(map[string]any{"type": typ, "turn_id": "t"}) {
			t.Fatalf("%s is queued", typ)
		}
	}
}

func TestAPlanKeepsOnlyTheWindowsThePlatformTakes(t *testing.T) {
	now := time.Unix(100, 0)
	sameJSON(t, codexPlan(decoded(t, `{"rateLimits":{"limitId":null,"primary":{"usedPercent":5,"windowDurationMins":0},
		"secondary":{"usedPercent":7,"windowDurationMins":10080,"resetsAt":null}}}`), now),
		`{"windows":[{"window_minutes":10080,"used_percent":7,"resets_at":null}],"read_at":100}`)
	if plan := codexPlan(decoded(t, `{"rateLimits":{"limitId":"codex","primary":null,"secondary":null}}`), now); plan != nil {
		t.Fatalf("a plan without windows: %+v", plan)
	}
	if plan := claudePlan(decoded(t, `{"rate_limit_info":{"status":"allowed"}}`), now); plan != nil {
		t.Fatalf("an account without plan windows: %+v", plan)
	}
}
