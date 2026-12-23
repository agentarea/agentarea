package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/blob"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

func scriptService(b blob.Store, caller ToolCaller) *Service {
	return New(Deps{Blob: b, Log: quiet(), Pricing: eurPricing{}, Tools: map[string]ToolCaller{"mcp": caller}})
}

type answering struct {
	out ToolOutput
	got []ToolInvocation
}

func (a *answering) Call(_ context.Context, inv ToolInvocation) (ToolOutput, error) {
	a.got = append(a.got, inv)
	return a.out, nil
}

func scriptStart(source string) *ScriptStart {
	return &ScriptStart{Source: source, Now: time.UnixMilli(1766480000000), Namespaces: []api.CodeNamespace{{Name: "crm", Tools: []api.CodeTool{
		{Method: "list", Tool: "mcp__crm__list", Type: "tools.crm.list(): Promise<any>"},
	}}}}
}

// playScript runs source as the run does: a round, its calls through ExecuteTool, a round.
func playScript(t *testing.T, s *Service, source string) (ScriptResult, []ToolResult) {
	t.Helper()
	round := ScriptRound{TaskID: "t1", FilesTaskID: "t1", Script: "s1", Start: scriptStart(source)}
	var made []ToolResult
	for {
		res, err := s.RunScript(context.Background(), testPrincipal(), round)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Pending) == 0 {
			return res, made
		}
		for _, c := range res.Pending {
			r, err := s.ExecuteTool(context.Background(), testPrincipal(), ToolCall{
				TaskID: "t1", ToolCallID: "c1", ToolName: c.Tool, Args: c.Args, Script: "s1", ScriptCall: c.N,
				Binding: api.ToolBinding{Source: "mcp", MCP: &api.MCPBinding{InstanceID: "crm-1", RawName: "list"}},
			})
			if err != nil {
				t.Fatal(err)
			}
			made = append(made, r)
			if !r.Kept {
				round.Refused = append(round.Refused, ScriptRefusal{N: c.N, Tool: c.Tool, Error: r.Out.Error})
			}
		}
		round.Start, round.Settled = nil, round.Settled+len(res.Pending)
	}
}

func TestAScriptReadsAnAnswerWholeAndTheRunAPreview(t *testing.T) {
	rows := make([]map[string]any, 3000)
	for i := range rows {
		rows[i] = map[string]any{"id": i, "name": "a deal with a name"}
	}
	raw, _ := json.Marshal(rows)
	for name, out := range map[string]ToolOutput{
		"text":       {Success: true, Result: string(raw)},
		"structured": {Success: true, Result: "3000 deals", StructuredContent: rows},
	} {
		tool := &answering{out: out}
		res, made := playScript(t, scriptService(newMemBlob(), tool), `const d = await tools.crm.list(); return d.length + d[2999].id;`)
		if !res.Success || res.Result != "5999" {
			t.Fatalf("%s: %+v", name, res)
		}
		if !tool.got[0].ForScript || made[0].Out.StructuredContent != nil || len(made[0].Out.Result) > scriptAnswerPreview+100 {
			t.Fatalf("%s: the run got %d chars, structured %v", name, len(made[0].Out.Result), made[0].Out.StructuredContent != nil)
		}
	}
}

func TestAFailedToolIsTheScriptsError(t *testing.T) {
	res, made := playScript(t, scriptService(newMemBlob(), &answering{out: ToolOutput{Error: "HTTP 403: no access"}}),
		`try { await tools.crm.list(); } catch (e) { return e.message; }`)
	if res.Result != "HTTP 403: no access" || !made[0].Kept {
		t.Fatalf("%+v, %+v", res, made)
	}
}

func TestALongValueIsKeptWholeAsAFile(t *testing.T) {
	ws := &taskFiles{}
	s := scriptService(newMemBlob(), &answering{out: ToolOutput{Success: true, Result: "[]"}})
	s.d.Workspace = ws
	res, _ := playScript(t, s, `console.log("made it"); return Array.from({ length: 5000 }, (_, i) => i);`)
	if !strings.HasPrefix(res.Result, "Log:\nmade it\n\nReturned:\n") || !strings.Contains(res.Result, "inputs/tool-outputs/script_s1.json") || len(res.Result) > 3000 {
		t.Fatalf("result %.600s", res.Result)
	}
	var kept []int
	if err := json.Unmarshal(ws.files[testPrincipal().WorkspaceID+"/t1/inputs/tool-outputs/script_s1.json"], &kept); err != nil || len(kept) != 5000 {
		t.Fatalf("kept %d numbers, %v", len(kept), err)
	}
}

func TestSourceThatDoesNotParseIsTheScriptsResult(t *testing.T) {
	res, _ := playScript(t, scriptService(newMemBlob(), nil), `return (;`)
	if res.Success || !strings.HasPrefix(res.Error, "the code does not parse: ") {
		t.Fatalf("%+v", res)
	}
}

type brokenPuts struct {
	*memBlob
	from int
	puts int
}

func (b *brokenPuts) Put(ctx context.Context, key string, body io.Reader, n int64, o blob.PutOptions) error {
	if b.puts++; b.puts > b.from {
		return errors.New("storage is down")
	}
	return b.memBlob.Put(ctx, key, body, n, o)
}

// The tool ran: an error of the activity would run it again.
func TestAnAnswerThatCannotBeKeptIsNotAskedForAgain(t *testing.T) {
	tool := &answering{out: ToolOutput{Success: true, Result: "sent"}}
	b := &brokenPuts{memBlob: newMemBlob(), from: 1}
	res, made := playScript(t, scriptService(b, tool), `try { await tools.crm.list(); } catch (e) { return e.message; }`)
	if len(tool.got) != 1 || b.puts != 1+keepAttempts || made[0].Out.Success || res.Result != "the tool ran, but its answer was lost: storage is down" {
		t.Fatalf("%d calls, %d puts, %+v", len(tool.got), b.puts, res)
	}
}

func TestAnswersAreReadFromTheTasksOwnStore(t *testing.T) {
	b := newMemBlob()
	playScript(t, scriptService(b, &answering{out: ToolOutput{Success: true, Result: "[]"}}), `return tools.crm.list();`)
	p := testPrincipal()
	for _, key := range []string{domain.CodeKey(p.WorkspaceID, "t1", "s1", "script"), domain.CodeKey(p.WorkspaceID, "t1", "s1", "0")} {
		if _, ok := b.m[key]; !ok {
			t.Errorf("%s is not kept", key)
		}
	}
}

func TestALargeBatchIsMadeInSeveralRounds(t *testing.T) {
	tool := &answering{out: ToolOutput{Success: true, Result: `1`}}
	res, made := playScript(t, scriptService(newMemBlob(), tool), `
		const r = await Promise.all(Array.from({ length: 120 }, (_, i) => tools.crm.list({ i, body: "x".repeat(i < 10 ? 200000 : 10) })));
		return r.length;`)
	if res.Result != "120" || len(made) != 120 {
		t.Fatalf("%+v after %d calls", res, len(made))
	}
	for i, inv := range tool.got {
		if inv.Args["i"] != float64(i) {
			t.Fatalf("call %d had the arguments of %v", i, inv.Args["i"])
		}
	}
}

func TestAnswersTooLargeTogetherAreNotLoaded(t *testing.T) {
	big, _ := json.Marshal(strings.Repeat("x", 7<<20))
	res, _ := playScript(t, scriptService(newMemBlob(), &answering{out: ToolOutput{Success: true, Result: string(big)}}),
		`await Promise.all([1, 2, 3].map(() => tools.crm.list())); return 1;`)
	if res.Success || !strings.Contains(res.Error, "more than the 16 MiB a script can hold") || !strings.Contains(res.Error, "3 tool call(s)") {
		t.Fatalf("%+v", res)
	}
}
