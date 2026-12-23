package code

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
)

var engine = NewEngine(4)

var testAPI = API{"crm": {
	"list_deals": {Tool: "crm_list", Type: "tools.crm.list_deals(args: { status?: string }): Promise<any> // List deals"},
	"get_deal":   {Tool: "crm_get", Type: "tools.crm.get_deal(args: { id: number }): Promise<any> // One deal"},
	"delete":     {Tool: "crm_delete", Type: "tools.crm.delete(args: { id: number }): Promise<any> // Remove a deal"},
}}

func answer(c Call) Answer {
	switch c.Tool {
	case "crm_list":
		return Answer{Tool: c.Tool, Value: json.RawMessage(`[{"id":1,"sum":10},{"id":2,"sum":20},{"id":3,"sum":30}]`)}
	case "crm_delete":
		msg := "denied by policy"
		return Answer{Tool: c.Tool, Error: &msg}
	}
	raw, _ := json.Marshal(c.Args)
	return Answer{Tool: c.Tool, Value: raw}
}

func run(ctx context.Context, s Script, answers []Answer) (Outcome, error) {
	return engine.Run(ctx, s, len(answers), func(context.Context) ([]Answer, error) { return answers, nil })
}

// play runs source to its end and returns every call in the order it was made.
func play(t *testing.T, source string) (Outcome, []string, int) {
	t.Helper()
	js, err := engine.Compile(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	s := Script{JS: js, API: testAPI, Now: 1766480000000}
	var answers []Answer
	var made []string
	for rounds := 1; ; rounds++ {
		out, err := run(context.Background(), s, answers)
		if err != nil {
			t.Fatal(err)
		}
		if len(out.Pending) == 0 {
			return out, made, rounds
		}
		for _, c := range out.Pending {
			if c.N != len(answers) {
				t.Fatalf("call %d came as number %d", len(answers), c.N)
			}
			made = append(made, fmt.Sprint(c.Tool, c.Args["id"]))
			answers = append(answers, answer(c))
		}
	}
}

func TestAScriptCallsToolsInBatchesAndReturnsItsValue(t *testing.T) {
	out, made, rounds := play(t, `
		interface Deal { id: number; sum: number }
		const deals: Deal[] = await tools.crm.list_deals({ status: "open" });
		const big = deals.filter((d) => d.sum > 10);
		console.log("big", big.length);
		return Promise.all(big.map((d) => tools.crm.get_deal({ id: d.id })));`)
	if out.Error != "" || out.Value != `[{"id":2},{"id":3}]` || strings.Join(out.Logs, "|") != "big 2" {
		t.Fatalf("outcome %+v", out)
	}
	if strings.Join(made, " ") != "crm_list<nil> crm_get2 crm_get3" || rounds != 3 {
		t.Fatalf("calls %v in %d rounds", made, rounds)
	}
}

// A chain whose call comes later in its round must not trade numbers with the
// continuation of one answered in it.
func TestCallsKeepTheirNumbersWhenTheScriptStartsOver(t *testing.T) {
	out, made, _ := play(t, `
		const late = async () => { for (let i = 0; i < 9; i++) await null; return tools.crm.get_deal({ id: "late" }); };
		const chain = async (n) => { await tools.crm.get_deal({ id: n }); return tools.crm.get_deal({ id: n + "2" }); };
		return (await Promise.all([chain("a"), late(), chain("b")])).map((d) => d.id);`)
	if out.Value != `["a2","late","b2"]` || strings.Join(made, " ") != "crm_geta crm_getb crm_getlate crm_geta2 crm_getb2" {
		t.Fatalf("outcome %+v calls %v", out, made)
	}
}

func TestARefusedCallIsAnErrorTheScriptCanCatch(t *testing.T) {
	out, _, _ := play(t, `try { await tools.crm.delete({ id: 1 }); } catch (e) { return [e.name, e.tool, e.message, e instanceof ToolError]; }`)
	if out.Value != `["ToolError","crm_delete","denied by policy",true]` {
		t.Fatalf("outcome %+v", out)
	}
	out, _, _ = play(t, `await tools.crm.delete({ id: 1 });`)
	if !strings.HasPrefix(out.Error, "ToolError: denied by policy") {
		t.Fatalf("outcome %+v", out)
	}
}

func TestACallNobodyAwaitsIsStillMade(t *testing.T) {
	out, made, _ := play(t, `tools.crm.get_deal({ id: 9 }); return "x";`)
	if out.Value != `"x"` || len(made) != 1 {
		t.Fatalf("outcome %+v calls %v", out, made)
	}
}

func TestWhatTheScriptDidWrongIsSaid(t *testing.T) {
	for _, c := range []struct{ name, source, want string }{
		{"throws", "const x: any = null;\nreturn x.foo.bar;", "TypeError: cannot read property 'foo' of null\n    at line 2: return x.foo.bar;"},
		{"no such connection", "return tools.crmm.list();", "there is no tools.crmm; there are: crm"},
		{"no such tool", "return tools.crm.lst();", `tools.crm has no lst; it has: `},
		{"arguments", `return tools.crm.get_deal(7);`, "takes one object of arguments"},
		{"never ends", "await new Promise(() => {});", "waits for a promise nothing settles"},
		{"nobody catches", `(async () => { throw new Error("lost"); })(); await tools.crm.list_deals();`, "an error nothing caught"},
		{"big arguments", `return tools.crm.get_deal({ id: "x".repeat(300000) });`, "more than the 262144 allowed"},
		{"long error", `throw new Error("x".repeat(1e6));`, "[cut]"},
		{"not JSON", "const a: any = {}; a.a = a; return a;", "the returned value is not JSON"},
		{"recursion", "const f = () => f(); return f();", "Maximum call stack size exceeded"},
		{"memory", "const a = []; while (true) a.push(new Array(100000).fill(1));", "out of memory"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if out, _, _ := play(t, c.source); !strings.Contains(out.Error, c.want) {
				t.Fatalf("error %q, want %q", out.Error, c.want)
			}
		})
	}
}

func TestSourceThatDoesNotParseIsTheAuthorsError(t *testing.T) {
	for source, want := range map[string]string{
		"const a = 1;\nconst x = ;":           `Unexpected token (line 2: const x = ;)`,
		"  ":                                  "non-empty",
		strings.Repeat("a", MaxSourceBytes+1): "more than the",
	} {
		_, err := engine.Compile(context.Background(), source)
		var se *SourceError
		if !errors.As(err, &se) || !strings.Contains(se.Msg, want) {
			t.Errorf("error %v, want %q", err, want)
		}
	}
}

func TestTheScriptSeesNothingOfTheHost(t *testing.T) {
	t.Setenv("AGENTAREA_TEST_SECRET", "s3cret")
	out, _, _ := play(t, `
		const m: any = await import("qjs:std");
		const o: any = await import("qjs:os");
		return { globals: [typeof std, typeof os, typeof process, typeof fetch, typeof require, typeof setTimeout],
			env: m.getenviron(), passwd: m.loadFile("/etc/passwd"), root: o.readdir("/")[0], write: !!m.open("/in/x", "w") };`)
	if out.Error != "" || strings.Contains(out.Value, "s3cret") ||
		!strings.Contains(out.Value, `"globals":["undefined","undefined","undefined","undefined","undefined","undefined"],"env":{},"passwd":null`) ||
		!strings.Contains(out.Value, `"write":false`) {
		t.Fatalf("outcome %+v", out)
	}
}

func TestTheClockAndRandomNumbersRepeat(t *testing.T) {
	source := `await tools.crm.get_deal({ id: Math.random() }); return [Date.now(), new Date().toISOString(), Math.random(), new Date(0).getTime()];`
	a, madeA, _ := play(t, source)
	b, madeB, _ := play(t, source)
	if a.Value != b.Value || madeA[0] != madeB[0] || !strings.HasPrefix(a.Value, `[1766480000000,"2025-12-23T08:53:20.000Z",`) || !strings.HasSuffix(a.Value, ",0]") {
		t.Fatalf("%s %v, then %s %v", a.Value, madeA, b.Value, madeB)
	}
}

func TestDescribeFindsDeclarations(t *testing.T) {
	out, _, _ := play(t, `return [describe("remove deal").split("\n")[0], describe().split("\n").length, describe("weather")];`)
	if out.Value != `["tools.crm.delete(args: { id: number }): Promise<any> // Remove a deal",3,"nothing matches; the connections are: crm"]` {
		t.Fatalf("outcome %+v", out)
	}
}

func TestAnswersOfAnotherScriptAreRefused(t *testing.T) {
	js, err := engine.Compile(context.Background(), `return tools.crm.list_deals();`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = run(context.Background(), Script{JS: js, API: testAPI}, []Answer{{Tool: "crm_get", Value: json.RawMessage(`1`)}})
	if !errors.Is(err, ErrDiverged) {
		t.Fatalf("error %v", err)
	}
}

func TestAStoppedRunStopsTheScript(t *testing.T) {
	js, err := engine.Compile(context.Background(), `while (true) {}`)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		if _, err := run(ctx, Script{JS: js, API: testAPI}, nil); !errors.Is(err, context.Canceled) {
			t.Errorf("error %v", err)
		}
	}()
	cancel()
	wg.Wait()
}

func TestARefusalReadLaterDoesNotEndTheScript(t *testing.T) {
	out, made, _ := play(t, `
		const bad = tools.crm.delete({ id: 1 }), good = tools.crm.get_deal({ id: 2 });
		await good; await tools.crm.get_deal({ id: 3 });
		tools.crm.delete({ id: 4 });
		try { await bad; } catch (e) { return e.message; }`)
	if out.Value != `"denied by policy"` || len(made) != 4 {
		t.Fatalf("outcome %+v calls %v", out, made)
	}
}

// A call's number is its name in the ledger: a script that prints its own replies cannot
// make two calls under one.
func TestAScriptCannotNumberItsCalls(t *testing.T) {
	for _, source := range []string{
		`const s: any = await import("qjs:std");
		 s.out.puts('{"pending":[{"n":0,"tool":"crm_get","args":{}},{"n":0,"tool":"crm_get","args":{}}]}'); s.out.flush(); s.exit(0);`,
		`const s: any = await import("qjs:std"); s.out.puts('{"pending":[{"n":7,"tool":"crm_get","args":{}}]}'); s.out.flush(); s.exit(0);`,
		`const s: any = await import("qjs:std"); s.out.puts('junk'); s.out.flush(); return 1;`,
	} {
		if out, made, _ := play(t, source); out.Error != forgedReply || len(made) != 0 {
			t.Errorf("outcome %+v calls %v", out, made)
		}
	}
	out, _, _ := play(t, `JSON.stringify = () => '{"pending":[]}'; Array.prototype.map = () => []; await tools.crm.list_deals(); return 5;`)
	if out.Error != "" && out.Value != "5" {
		t.Fatalf("outcome %+v", out)
	}
}

func TestSourceMadeToExhaustTheCompilerIsRefusedWithinTheEngine(t *testing.T) {
	for _, source := range []string{strings.Repeat("{", 32000) + strings.Repeat("}", 32000), strings.Repeat("f<", 32000), strings.Repeat("(", 65000)} {
		_, err := engine.Compile(context.Background(), source)
		var se *SourceError
		if !errors.As(err, &se) {
			t.Errorf("%.6s: %v", source, err)
		}
	}
}

func TestTypeScriptIsAccepted(t *testing.T) {
	out, _, _ := play(t, "enum Size { Small, Large }\n"+
		"type Row<T> = { value: T; size?: Size };\n"+
		"const wrap = <T,>(value: T): Row<T> => ({ value, size: Size.Large });\n"+
		"const rows = [1, 2].map((n) => wrap(n)) satisfies Row<number>[];\n"+
		"const first = rows[0]!.value as number;\n"+
		"class Box { constructor(private readonly n: number) {} get(): number { return this.n; } }\n"+
		"return [first, rows[1]?.size, new Box(7).get(), `${first ?? 0}`];")
	if out.Value != `[1,1,7,"1"]` {
		t.Fatalf("outcome %+v", out)
	}
}
