---
title: Set a budget
type: guide
description: "Cap monthly spend, per-run spend, service spend or tokens for a workspace, agent, user or single task, and confirm the ceiling reached the run."
prerequisites:
  - /concepts/governance/budgets-and-quotas
related:
  - /guides/governance/authorize-a-tool-call
  - /guides/governance/review-the-audit-trail
  - /concepts/governance/policy-engine
last_updated: 2026-07-29
---

Do this to bound what an agent can spend before it spends it. There are four
ceilings — monthly spend, per-run spend, service spend and tokens — and they are
enforced in different places, so choosing the right one matters more than the
number.

Do not use a budget to stop an agent doing something specific; that is a
[tool rule](/guides/governance/authorize-a-tool-call). And do not expect a
tightened budget to interrupt a task that is already running.

Spend ceilings count money only, and a reached one stops only what costs money.
A model on a subscription plan, such as a ChatGPT sign-in, costs nothing per
call: it spends the plan's usage windows, which each call logs as `plan_quota`
on `llm.call.completed`. A task on such a model, or on a harness client (Codex,
Claude Code), starts and goes on past a reached monthly cap; the token and loop
limits bound it, and its own run cap counts what its tools spend. So a monthly cap of `0` means "subscriptions only": agents on
paid models are refused, the others work.

In such a task AgentArea's own tools keep working, except the tools that call
other models (`agentarea/llm`, `agentarea/media`), and so do connections on your
own keys that name no price: AgentArea charges nothing for them and cannot count
them. A tool with a price is refused. If the vendor behind a connection bills you
per call, set the cost on that connection, so that caps count it and stop it; see
[tool costs](/reference/tool-costs). What is left of the plan is on the provider's
card in **Models**: ChatGPT counts the whole account, so work done outside
AgentArea is in it too.

New workspaces are seeded with a baseline: 500.00 USD per month, 50.00 USD per
run, 20,000,000 tokens total and 100,000 tokens per call. You are usually
adjusting those rather than creating them from nothing.

## Prerequisites

<Info>
- You can create policy rules through `/v1/workspaces/{workspace}/policies`.
- Read [budgets and quotas](/concepts/governance/budgets-and-quotas), in
  particular which ceiling is admission-only.

Examples assume `API=http://localhost:8000`, a bearer token in `$TOKEN`, and your workspace slug in `$WORKSPACE` (see [workspace scoping](/api-reference/introduction#workspace-scoping)).
</Info>

## Steps

<Steps titleSize="h3">
  <Step title="Choose the ceiling">
    | Ceiling | Target and params | Enforced | Pick when |
    |---|---|---|---|
    | Monthly spend | `spend`, `{"amount_usd": "...", "period": "month"}` | task creation | you need a hard stop on workspace spend per calendar month |
    | Per-run spend | `spend`, `{"amount_usd": "...", "period": "run"}` | inside the loop and before each LLM and tool call | you need to bound one runaway task |
    | One model | `spend`, `{"amount_usd": "...", "model": "gemini-4-argon"}`, `period` `month` or `run` | before each call of that model | one model is expensive and the others are not |
    | Calls through `agentarea/llm` | `spend`, `{"amount_usd": "...", "tool": "llm_call"}` (or `llm_decide`), `period` `month` or `run` | before each call of that tool | the agent calls other models as a tool |
    | Service spend | `service`, `{"amount_usd": "..."}` | before each tool call | the agent makes paid calls on your behalf |
    | Tokens | `tokens`, `{"max_tokens": N}` | before each LLM call | you bound by context rather than cost |

    Amounts are accepted as a string or a number; use a decimal string such as
    `"250.00"` to avoid float rounding. They come back as strings.
  </Step>

  <Step title="Create the cap">
    ```bash
    curl -s -X POST "$API/v1/workspaces/$WORKSPACE/policies" \
      -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
      -d '{
            "subject_type": "workspace",
            "subject_id": "'"$WORKSPACE_ID"'",
            "target": "spend",
            "effect": "cap",
            "params": {"amount_usd": "250.00", "period": "month"}
          }'
    ```

    Scope it more tightly by changing the subject. `subject_type: "agent"` with the
    agent UUID bounds one agent; `subject_type: "user"` with a user id bounds
    whatever that person launches. Lower scopes may only lower the number.
  </Step>

  <Step title="Adjust an existing cap instead of stacking one">
    The workspace baseline already contains a monthly and a per-run cap. Find the row
    and patch it rather than adding a second:

    ```bash
    curl -s -H "Authorization: Bearer $TOKEN" \
      "$API/v1/workspaces/$WORKSPACE/policies?subject_type=workspace&subject_id=$WORKSPACE_ID&effect=cap" \
      | python3 -c '
    import json,sys
    for r in json.load(sys.stdin):
        print(r["id"], r["target"], r["params"])'
    ```

    ```bash
    curl -s -X PATCH "$API/v1/workspaces/$WORKSPACE/policies/$RULE_ID" \
      -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
      -d '{"params": {"amount_usd": "100.00", "period": "month"}}'
    ```

    `PATCH` replaces `params` wholesale, so include `period` even when only the
    amount changes. To switch a cap off without deleting it, send
    `{"enabled": false}` — disabled rules are skipped when the layer compiles.
  </Step>

  <Step title="Bound a single task">
    A per-task ceiling rides on task creation:

    ```bash
    curl -s -X POST "$API/v1/workspaces/$WORKSPACE/agents/$AGENT_ID/tasks/" \
      -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
      -d '{
            "description": "Summarise the Q3 report",
            "task_policy": {"budget": {"run_budget_usd": "2.50"}}
          }'
    ```

    This can only tighten. A task asking for more than the agent or workspace allows
    is rejected.
  </Step>
</Steps>

## Verify

**Preview the merged ceiling** before running anything:

```bash
curl -s -X POST "$API/v1/workspaces/$WORKSPACE/governance/effective-policy/preview" \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"agent_id": "'"$AGENT_ID"'"}' \
  | python3 -c 'import json,sys; d=json.load(sys.stdin)["effective_policy"]; print(json.dumps({"budget": d.get("budget"), "tokens": d.get("tokens")}, indent=2))'
```

```json
{
  "budget": {
    "monthly_spend_cap_usd": "100.00",
    "run_budget_usd": "50.00",
    "service_budget_usd": null
  },
  "tokens": {
    "max_tokens": 20000000,
    "max_tokens_per_call": 100000
  }
}
```

**Confirm the snapshot a task carries:**

```bash
curl -s -H "Authorization: Bearer $TOKEN" \
  "$API/v1/workspaces/$WORKSPACE/governance/task-policy-snapshots/$TASK_ID" \
  | python3 -m json.tool
```

**Confirm the monthly cap bites.** Once month-to-date spend reaches the cap, task
creation returns HTTP 402 with a problem document naming the numbers:

```json
{
  "code": "budget_cap_exceeded",
  "current_mtd_usd": 251.4,
  "cap_usd": 250.0,
  "workspace_id": "..."
}
```

The streaming create route (`POST .../tasks/`) opens the stream and sends one
`error` event instead, with `error_type: "monthly_spend_cap_exceeded"` and the
same `current_mtd_usd`, `cap_usd` and `currency`.

**Confirm the run budget bites.** The loop emits `budget.warning` at 80 percent
and `budget.exceeded` when it stops:

```bash
curl -s -H "Authorization: Bearer $TOKEN" \
  "$API/v1/workspaces/$WORKSPACE/agents/$AGENT_ID/tasks/$TASK_ID/events" \
  | python3 -c '
import json,sys
for e in json.load(sys.stdin)["events"]:
    if e["event_type"] in ("budget.warning", "budget.exceeded", "service.budget_warning", "service.budget_exceeded"):
        print(e["event_type"], e["message"])'
```

## Troubleshooting

<AccordionGroup>
  <Accordion title="`422` when creating the rule or previewing">
    A lower scope tried to raise a higher one's ceiling. Budgets merge by taking
    the minimum, and the resolver rejects rather than silently clamping so the
    mistake is visible. Raise the parent first, or lower the child.
  </Accordion>
  <Accordion title="The cap was set and the task still overspent">
    The monthly cap is admission control only. A task that starts under the cap
    runs to completion no matter how far past the cap the workspace goes, and
    the check is a read-then-decide with no lock, so concurrent task creation
    can cross it. For a hard per-task bound use the run budget, which is
    enforced inside the loop and before each call.
  </Accordion>
  <Accordion title="Month-to-date looks wrong">
    It is summed from `total_cost` on the workspace's task rows from the first
    of the current UTC month. Spend from a task still in flight is not fully
    counted until it finishes, so the figure trails reality while work is
    running.
  </Accordion>
  <Accordion title="A task is rejected because a ceiling is missing">
    Runtime execution requires an explicit run budget, total and per-call token
    ceilings, and agent-loop limits in the resolved governance snapshot.
    Deleting the persisted workspace defaults does not reveal a built-in numeric
    fallback; it makes the runtime contract invalid. Restore the missing policy
    rows and re-check the preview output.
  </Accordion>
  <Accordion title="`max_tokens_per_call` appears lower than expected">
    It is enforced on every LLM call. The resolver takes the strictest positive
    value from the effective policy, the request, and the model's declared
    output capability, so inspect all three sources before changing the
    workspace rule.
  </Accordion>
  <Accordion title="The numbers do not match between the loop and the per-call gate">
    They are two enforcement points reading one resolved ceiling — the tighter
    of the per-request budget and the policy value. If they disagree, the
    request carried its own `budget_usd` ; the minimum wins, so check what the
    caller sent.
  </Accordion>
  <Accordion title="A budget denial appears as a failed activity, not a graceful stop">
    The per-call gate raises rather than returning a message the model can
    answer. The graceful path — the loop noticing exhaustion and completing —
    comes from the in-workflow tracker. Both are expected; which you see depends
    on where the ceiling was crossed.
  </Accordion>
</AccordionGroup>

## Related

<Columns cols={2}>
  <Card title="Budgets and quotas" icon="scale-balanced" href="/concepts/governance/budgets-and-quotas">
    The enforcement points and their thresholds
  </Card>
  <Card title="The policy engine" icon="scale-balanced" href="/concepts/governance/policy-engine">
    How ceilings merge across scopes
  </Card>
  <Card title="Authorize a tool call" icon="scale-balanced" href="/guides/governance/authorize-a-tool-call">
    The other restriction you write as a policy rule
  </Card>
</Columns>
