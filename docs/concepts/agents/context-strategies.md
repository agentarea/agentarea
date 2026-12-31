---
title: Context strategies
type: concept
description: "How a run keeps its context small: large tool outputs moved to files, history preserved before compaction, and heavy tool sources reached on demand."
prerequisites:
  - /concepts/agents/what-is-an-agent
  - /concepts/execution/tasks
related:
  - /concepts/agents/skills
  - /concepts/execution/durable-execution
  - /concepts/execution/artifacts
  - /concepts/integration/mcp
last_updated: 2026-12-23
---

A long agent run fills its context window with material it will never read
again: a 40,000-character command output, twelve tool schemas it never called,
thirty turns of a conversation whose conclusion is one sentence. A context
strategy decides what the runtime does about that — what gets moved out of the
prompt and left retrievable, and what gets withheld until asked for.

There are two values, `static` and `hybrid`, and `hybrid` is the default. What
the model is shown of the agent's tools does not depend on the strategy: heavy
sources are reached [on demand](#tools-on-demand) under both.

## The problem

Context windows are large, but they are not the binding constraint people
expect. Three separate pressures push against them, and they want different
answers.

The first is a single enormous tool result. One `find` over a big tree can spend
a third of a window on output the agent needed two lines of. Truncating loses
the two lines as often as not.

The second is accumulated history. Compaction — summarizing old turns to reclaim
room — is the standard answer, and it is lossy by construction. Once a turn has
been summarized, a question that depends on its detail has nowhere to go.

The third is tool schemas. An agent with eight MCP servers attached carries
every tool definition from all eight on every request, whether or not this task
touches any of them, and schemas are not small.

## How AgentArea approaches it

### What each strategy turns on

| | `static` | `hybrid` (default) |
|---|---|---|
| Offload large tool outputs | no | yes |
| Preserve history before compaction | no | yes |

Note what is *not* in the table: compaction itself. Compaction runs under both
strategies. What `static` gives up is the preservation of what compaction
discards, not the discarding.

### Resolution

The strategy is resolved once, with the rest of the run's configuration: the
model spec's `default_context_strategy`, then `"hybrid"`. The resolved value is
carried across continue-as-new, so a long run does not change strategy
mid-flight. `dynamic`, a value of earlier versions, reads as `hybrid`.

An unrecognized value does not raise. It resolves to `hybrid`. See Limits — this
matters more than it sounds.

### Output offloading

Under `hybrid`, a tool result longer than 8,000 characters (about
2,000 tokens) is written as a task file, `inputs/tool-outputs/<id>.json` (or
`.txt` when the result is not JSON), and replaced in the conversation by a
summary. The file sits with the task's other inputs, so a sandbox the task
already runs receives it, and a shell can process it with `jq` or `python`.
A subtask's outputs go to the task whose files it works on.

The summary is not a truncation. It carries a header naming the file with
the exact character and line counts, then the first 500 characters, then — if
the content is longer than head plus tail — the last 200 characters, and it ends
by telling the model how to get the rest:

```text
[Output stored in inputs/tool-outputs/<id>.json — 41,208 chars, 913 lines]
Preview:
<first 500 chars>
...
<last 200 chars>

Read it with read_file("inputs/tool-outputs/<id>.json"), narrowed with grep,
head or tail, or process it in the shell, e.g. with jq or python.
```

`read_file` is a built-in tool every agent has, with or without the files
toolset. It reads a path under `inputs/` from the task workspace without
starting a sandbox, and any other path from the sandbox. Its `grep`
parameter is the point. The common case is not "read all 41,000
characters back" but "find the three lines that matter", and offloading turns an
unaffordable read into an affordable search. A text read is itself capped at
16,000 characters and is never offloaded again.

Offloading is best-effort in both directions. If the store fails inside the
workflow, the full content stays in the conversation — the agent is never
blocked by a storage outage. The same offload applied inside an activity, where
the payload would otherwise become Temporal history, degrades differently: it
truncates at 8,000 characters and says so explicitly in the text.

### History preservation

Under `hybrid`, the messages about to be compacted are written to
object storage as a numbered chunk first, and a counter increments. Compaction
then proceeds as usual.

This makes `recall_history` meaningfully better. When the model calls it with a
`grep` or `tool_name` filter and at least one chunk has been stored, the
workflow searches the preserved chunks in object storage and returns up to 20
matches. Only if that search finds nothing or fails does it fall back to
querying the database event log.

Under `static` there are no chunks, so `recall_history` has only the event-log
fallback.

Preservation is also best-effort — a failed store logs a warning and compaction
continues, because refusing to compact would leave the run wedged against its
context limit.

### When compaction happens

Usage is tracked against an effective limit of the model's context window less a
15% reserve for output. A warning fires at 60% of that limit; compaction
triggers at 75%.

Compaction cannot cut anywhere. `find_compaction_boundary` searches from the
largest possible split downwards for one that keeps the last 4 messages, does
not orphan a tool result whose originating tool call would be removed, and does
not drop [activated skill content](/concepts/agents/skills). If no such boundary
exists it returns 0 and compaction is skipped with a warning.

### Tools on demand

Every model call carries the definitions of the tools in the model's list. While
they are light, the list is simply all of the agent's tools. When together they
pass 30,000 characters, the platform takes the heaviest connection or platform
toolset out of the list, whole, and repeats until the rest is light. Built-in
toolsets such as files and shell, and delegates, always stay. There is nothing
to switch on.

The prompt, before the agent's role, names what was taken out, with a short description of each tool as
long as it fits:

```text
## Tools on demand

### github: Issues, pull requests and code.
- mcp__github__create_issue: Create an issue in a repository.
- mcp__github__list_commits: List the commits of a branch.
```

Two tools reach them:

- `load_tools` returns the full description and parameters of the tools the
  model names, or of those that match its words.
- `call_tool` calls one of them with its arguments. A call without a required
  argument is not made; it answers with the tool's parameters instead.

`call_tool` exists only between the platform and the model. Policy, approval,
limits, spend and the task's log see `mcp__github__create_issue`. A tool policy denies is neither
named nor callable.

The model's list does not change while the run works. Providers cache a prompt
from its start, where the tools are, so adding a definition halfway would make
the provider read the whole conversation again at full price.

An OpenAPI connection whose tool config says `load_mode: "searchable"` is on
demand whatever it weighs.

The cost is one more model call, usually, before the first use of such a tool.
An agent that needs a few tools of a large connection does better still with
only those allowed in its settings: they then stay in the list.

## Limits

- **The per-agent override is not wired.** Resolution reads
  `agent_config["context_strategy"]` first, but the agent config the activity
  builds has no such field — `AgentConfigResult` carries only
  `default_context_strategy`. There is no `context_strategy` column on the agent
  and no API field for it. The agent-level override is always absent, so the
  model spec is the only thing that selects a strategy.
- **There is no auto-inference from the model name.** The model-spec DTO
  comments `default_context_strategy` as "Auto-inferred from model_name if
  None", and no inference exists. A null value resolves to `hybrid`.
- **An invalid value fails silently to `hybrid`.** Resolution catches the
  `ValueError` and returns `hybrid` with no log line, and the enum values are
  lowercase — so `"STATIC"` or `"Dynamic"` does not select what it looks like it
  selects, it selects `hybrid`.
- **Offloading is measured in characters, not tokens.** The 8,000-character
  threshold is documented as roughly 2,000 tokens, which holds for English prose
  and not for dense JSON, minified code, or non-Latin scripts.
- **The preview may not contain the useful part.** 500 characters of head and
  200 of tail is a small window on a 40,000-character output. The model has to
  decide from that whether a `read_file` call is warranted.
- **Offload and preservation failures are invisible to the agent.** Both log a
  warning and continue. Under `hybrid`, a storage outage means history is
  compacted without being preserved, and `recall_history` silently has less to
  find.
- **`static` still compacts.** Choosing `static` does not preserve the full
  conversation; it only means nothing is written to object storage before
  compaction discards it.

## Related

<Columns cols={2}>
  <Card title="Skills" icon="robot" href="/concepts/agents/skills">
    Activated skill content is exempt from compaction
  </Card>
  <Card title="What is an agent" icon="robot" href="/concepts/agents/what-is-an-agent">
    Where model selection lives, and therefore where the strategy is chosen
    today
  </Card>
  <Card title="Durable execution" icon="diagram-project" href="/concepts/execution/durable-execution">
    Continue-as-new, which the resolved strategy is carried across
  </Card>
  <Card title="Artifacts" icon="diagram-project" href="/concepts/execution/artifacts">
    The other thing a task writes to object storage
  </Card>
</Columns>
