---
title: Limits
type: reference
description: "Every ceiling, timeout, retry count and size bound on task execution and governance, with its persisted or deployment-owned source."
prerequisites: []
related:
  - /reference/policy-syntax
  - /reference/authorization-model
  - /reference/errors
  - /guides/governance/set-a-budget
last_updated: 2026-09-24
---

The numeric bounds on task execution, governance and the authorization graph.
Every value below is the value in source; overrides are listed per limit.

## Synopsis

A limit comes from one of three places, and that decides how you change it.

| Source | Changed by | Scope |
|---|---|---|
| Policy rule | `POST /v1/workspaces/{workspace}/policies`, or `task_policy` at task creation | Per workspace, agent, user or task, at runtime |
| Environment setting | Process environment or Helm values | Per deployment, at restart |
| Code constant | Editing the source and redeploying | Global |

## Fields

| Category | Source | Notes |
|---|---|---|
| Policy ceilings | Policy rule | Merge monotonically across four layers; a lower layer may only tighten. |
| Temporal and worker settings | Environment: `TEMPORAL_ADDRESS` / `TEMPORAL_NAMESPACE` (Temporal's own contract) and prefix `AGENTAREA_TEMPORAL_` | With `AGENTAREA_TASK_EXECUTOR=temporal`, the address, namespace and `AGENTAREA_TEMPORAL_QUEUE` are required, with no defaults. |
| Access-control settings | Environment, prefix `AGENTAREA_AUTHZ_` | See [Defaults and overrides](#defaults-and-overrides). |
| Agent-loop limits | Persisted effective policy | Required at task admission; runtime code has no numeric fallback. |
| Timeouts and retries | Environment or Temporal activity configuration | Per deployment. |
| Context and output sizes | Code constant | Not configurable. |
| Event-log bounds | Code constant | Apply to event projections only. |
| Pagination caps | Code constant | Clamped server-side. |

## Values

### Policy ceilings

| Limit | Default for a new workspace | Unit |
|---|---|---|
| `budget.monthly_spend_cap_usd` | `500.00` | billing currency per calendar month, UTC |
| `budget.agent_monthly_spend_cap_usd` | not seeded | billing currency per agent per calendar month, UTC |
| `budget.run_budget_usd` | `50.00` | billing currency per task |
| `budget.service_budget_usd` | not seeded | USD per task |
| `tokens.max_tokens` | `20000000` | tokens per task |
| `tokens.max_tokens_per_call` | `100000` | maximum output tokens for one LLM call |
| `execution.max_model_turns` | `300` | model turns per task |
| `execution.max_tool_calls_per_turn` | `50` | tool calls per model turn |
| `execution.max_tool_calls_total` | `3000` | tool calls per task |

The `_usd` spend ceilings are in the deployment's billing currency, which is USD
unless a `customer_pricing` extension says otherwise; `GET /v1/pricing/currency`
returns it. See [budgets and quotas](/concepts/governance/budgets-and-quotas#currency).

### Execution limits

The effective policy must contain run budget, total and per-call token ceilings,
model turns, per-turn tool calls, and total tool calls. Missing dimensions reject
task execution rather than selecting a code default. The values above are seed
data for a new workspace and become rows in the policy database; operators may
replace the seed file and existing workspace rules are not silently overwritten.

### Guard thresholds

Warning fires at the ratio; denial fires at full consumption.

| Guard | Warning threshold | Phase |
|---|---|---|
| `CostBudgetGuard` | 0.8 | pre-LLM and pre-tool |
| `ServiceBudgetGuard` | 0.8 | pre-tool |
| `TokenBudgetGuard` | 0.85 | pre-LLM |

### Timeouts

| Limit | Value |
|---|---|
| `ACTIVITY_TIMEOUT` | 5 minutes |
| `LLM_CALL_TIMEOUT` | 10 minutes |
| `TOOL_EXECUTION_TIMEOUT` | 35 minutes |
| `DELEGATION_TIMEOUT` | 10 minutes |
| `EVENT_PUBLISH_TIMEOUT` | 5 seconds |
| `HEARTBEAT_TIMEOUT` | 30 seconds |
| `CONTINUATION_TIMEOUT` | 24 hours |
| `AGENTAREA_AUTHZ_FGA_TIMEOUT` | 10.0 |

There is no timeout on a pending human approval.

### Retries

| Limit | Value |
|---|---|
| `DEFAULT_RETRY_ATTEMPTS` | 3 |
| `LLM_RETRY_ATTEMPTS` | 3 |
| `EVENT_PUBLISH_RETRY_ATTEMPTS` | 1 |

LLM calls retry transient failures with backoff. Permanent failures — auth,
quota, billing, an unknown model — fail fast via a non-retryable flag.

### Concurrency

| Limit | Value |
|---|---|
| `AGENTAREA_TEMPORAL_MAX_ACTIVITIES` | 10 |
| `AGENTAREA_TEMPORAL_MAX_WORKFLOWS` | 5 |

There is no per-workspace request rate limit, task concurrency quota, or tool
call rate limit.

[Model calls from your app](/guides/agents/call-models-from-your-app) are limited to
300 a minute for each API key.

### Context window management

| Limit | Value |
|---|---|
| `CONTEXT_COMPACT_THRESHOLD` | 0.75 |
| `CONTEXT_WARNING_THRESHOLD` | 0.60 |
| `CONTEXT_RESERVE_FOR_OUTPUT` | 0.15 |
| `MIN_RECENT_MESSAGES_TO_KEEP` | 6 |
| `TOKENS_PER_MESSAGE_OVERHEAD` | 4 tokens |

The context window itself has **no default**. It comes from the model spec, and a
task whose model declares no positive `context_window` fails at startup with
`InvalidExecutionSnapshot` rather than running against a guessed size.

### Output offloading

| Limit | Value |
|---|---|
| `TOOL_OUTPUT_OFFLOAD_CHARS` | 8000 characters |
| `OUTPUT_SUMMARY_HEAD_CHARS` | 500 |
| `OUTPUT_SUMMARY_TAIL_CHARS` | 200 |
| `READ_OUTPUT_MAX_RETURN_CHARS` | 16000 |
| `HISTORY_SEARCH_MAX_RESULTS` | 20 |

### Event-log bounds

Applied to Redis and database event projections. Activities and the model still
receive the original values.

| Limit | Value |
|---|---|
| Maximum string length kept inline | 2000 characters |
| Base64-like string omitted at | 256 characters |
| Control-character ratio treated as binary | above 0.02 |
| Maximum nesting depth | 10 |
| Maximum dictionary entries kept | 100 |
| Maximum list items kept | 100 |

Field names matching a secret pattern are replaced with `[redacted]`. Fields
carrying content, command text, stdout or stderr are replaced with a size marker.

### Pagination

| Endpoint area | Default | Maximum |
|---|---|---|
| Audit logs | 50 | 100, validated and clamped again server-side |
| OpenFGA bootstrap store and model listing | 100 per page | — |

## Enforcement

| Limit | Enforced at |
|---|---|
| `monthly_spend_cap_usd` | Task creation and continuation, run start and resume. The check has no lock, so concurrent creation can cross it. |
| `agent_monthly_spend_cap_usd` | Task creation and continuation, run start and resume, and after each paid model or tool call. Other runs of the same agent between two checks can cross it. |
| `run_budget_usd` | The workflow loop, and `CostBudgetGuard` before each LLM and tool call. |
| `service_budget_usd` | The workflow loop, and `ServiceBudgetGuard` before each tool call. |
| `max_tokens` | `TokenBudgetGuard` before each LLM call. |
| `max_tokens_per_call` | LLM call resolution; the strictest of policy, request, and model capability wins. |
| `execution.max_model_turns`, `execution.max_tool_calls_per_turn`, `execution.max_tool_calls_total` | The workflow loop and tool-call budget. |
| Timeouts and retries | Temporal activity options. |
| Event-log bounds | Event projection, before publish and persist. |

| Condition | Behaviour |
|---|---|
| A budget ceiling absent or not greater than zero | The guard allows unconditionally. `null` is not zero. |
| A required runtime policy dimension is missing | Task execution fails closed with the missing field named. |
| A service budget of zero or less | Treated as unlimited. |
| A guard raising an exception | Logged with a traceback; the pipeline continues. Fail-open for that dimension. |
| Month-to-date spend | Summed from the spend ledger (`cost_entries`) from the first of the current UTC month, as each paid call's event is stored. Wallet payments count only where USD is the billing currency. |
| Per-call cost | Read from the provider response where supplied; otherwise estimated at a flat rate per token. |

The `max_depth` parameter on the graph client's check accepts a value and
defaults to 10, but it is not sent in the request. Setting it has no effect.

## Defaults and overrides

Where a default exists in more than one place, the code default is authoritative
for a process started without the corresponding environment variable.

| Setting | Code default | `docker-compose.dev.yaml` | `docker-compose.yaml` | Helm |
|---|---|---|---|---|
| `AGENTAREA_AUTHZ_BACKEND` | `openfga` (the only accepted value) | `openfga` | `openfga` | `openfga` |
| `AGENTAREA_AUTHZ_FGA_BOOTSTRAP` | `false` | `true` | absent | `true` |
| `AGENTAREA_AUTHZ_FGA_APPLY_MODEL` | `false` | `true` | absent | `true` |
| `AGENTAREA_AUTHZ_FGA_STORE_NAME` | `agentarea` | `agentarea` | absent | — |
| `AGENTAREA_AUTHZ_FGA_URL` | `http://openfga:8080` | `http://openfga:8080` | absent | — |

`make up` runs `docker-compose.yaml` and `make up-dev` runs
`docker-compose.dev.yaml`. On the `make up` path the graph backend is `disabled`,
in which case every permission check returns allow.

| Setting | Code default | Override |
|---|---|---|
| `GOVERNANCE_DEFAULT_POLICIES_PATH` | unset, uses the packaged `config/default_policies.yaml` | Path to an alternative defaults file. A missing file means new workspaces start with no rules. |
| `AGENTAREA_TASK_EXECUTOR` | `temporal` | `direct` ignores the `TEMPORAL_*` settings. |
| `TEMPORAL_ADDRESS` | unset | Required when the executor is `temporal`; the first Temporal connection fails if missing. |
| `TEMPORAL_NAMESPACE` | unset | Required when the executor is `temporal`. |
| `AGENTAREA_TEMPORAL_QUEUE` | `""` | Required when the executor is `temporal`. |

Every constant listed under [Values](#values) that is not shown with an
environment prefix is a code constant with no override.

## Example

Tighten one task below the workspace ceiling. The effective run budget becomes
the minimum of the request value and every layer above it:

```json
{
  "description": "Summarise the Q3 report",
  "task_policy": {"budget": {"run_budget_usd": "2.50"}}
}
```

## Related

<Columns cols={2}>
  <Card title="Policy rule syntax" icon="book" href="/reference/policy-syntax">
    How to write the ceilings
  </Card>
  <Card title="Authorization model" icon="book" href="/reference/authorization-model">
    The access-control settings in full
  </Card>
  <Card title="Errors" icon="book" href="/reference/errors">
    What exceeding a limit returns
  </Card>
  <Card title="Budgets and quotas" icon="scale-balanced" href="/concepts/governance/budgets-and-quotas">
    How the monthly caps are enforced
  </Card>
</Columns>
