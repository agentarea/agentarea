---
title: MCP
type: concept
description: "What the Model Context Protocol gives an agent."
prerequisites:
  - /concepts/execution/tasks
related:
  - /concepts/integration/registry-and-catalog
  - /concepts/integration/bundles
  - /concepts/governance/tool-authorization
  - /concepts/execution/durable-execution
last_updated: 2026-07-29
---

The Model Context Protocol is an open standard for exposing tools to a language
model. A server advertises tools with JSON schemas; a client discovers them and
calls them. AgentArea's contribution is not the protocol — it is hosting the
servers, holding their credentials, authorizing every call, and giving each one
a stable governed endpoint.

## The problem

A useful agent needs to reach GitHub, a database, a search index, a payments
API. Each of those integrations is third-party code or a third-party endpoint,
and each needs a credential.

Wire them directly and three problems arrive together. The credential has to
reach whatever process makes the call, which means it reaches the agent's
execution context. There is no single place that can say "this agent may not
call `delete_repository`", so authorization is per-integration and inconsistent.
And a server that stops responding fails at tool-call time, deep inside a task,
where the only signal the user gets is a confused agent.

## How AgentArea approaches it

### Two records: spec and instance

`MCPServer` is the **spec** — what a server is. Name, slug, version, tags,
`env_schema` describing the inputs it needs, the raw registry `json_spec`, and
exactly one transport field: `remote_url`, `cmd`, or `docker_image_url`. It may
carry `registry_item_id` and `registry_url` recording where it came from.

`MCPServerInstance` is the **runtime** — one configured, credentialed copy in
one workspace. It points at a spec via `server_spec_id`, carries its own
`json_spec` (type, environment or headers, resolved `internal_url`), a
`verification` record, the discovered `tools`, a `network_scope`, an optional
`auth_config_id`, and `last_used_at`.

### Credentials: copied, or referenced

A value in an instance's `environment` or `headers` is either written into the
instance itself or names a workspace secret. A literal marked secret is copied
into a secret the instance owns, `mcp_instance_<id>_<NAME>`, and only its name
stays in `json_spec.env_vars`. A reference stays in `json_spec` as
`{"secret_name": "<workspace secret>"}`; nothing is copied, and reading the
instance returns the reference, never the value.

A reference is authorized when it is attached, the way a cloud role is passed
to a service: creating or updating the instance requires
[`can_use_secret`](/reference/authorization-model) on that secret, and the
request is refused with 403 otherwise. Only an instance may hold a reference:
a server spec is shared by every instance built from it and editable by anyone
with edit on it, so a spec carrying a reference is refused, and changing a
spec's endpoint, image or command takes `can_use_secret` on every secret its
instances reference. When the server starts — or, for a URL
server, on each request — the value is read from the instance's own workspace,
so a rotated secret reaches the next start. Only a user secret of that
workspace resolves, never a connection's own credential. A secret that is gone
or empty fails the start, or records a failed verification naming the header
and the secret, instead of passing an empty value. Revoking someone's access later does
not detach a reference they made; remove the reference to cut it. The instance
is registered as the secret's consumer, so the secret cannot be deleted while
the instance uses it.

A spec's `env_schema` entry marked `isSecret` has no `default`: the value
belongs to each instance, so a spec that sets one is refused with a field
error, and a spec read never returns one.

Every read of a secret on a server's behalf is logged at info, never as a row
and never with the value: `audit=secret_accessed` with `workspace_id`,
`instance_id` (or `connection_id` for an OpenAPI connection), `secret_names`
and a `purpose` of `container_start`, `url_instance_call`, `tool_call`,
`health_check`, `platform_toolset` or `openapi_call`. A tool call reads its
secrets each time, so this is a log record, not an audit table entry; ship the
logs to keep it.

### Three hosting shapes

| `type` | What runs | Endpoint |
|---|---|---|
| `url` | Nothing. The server is somebody else's. | The declared remote URL |
| `docker` | An image, provisioned by the Go MCP manager | `http://mcp-{instance_id}:{port}`, default port 8000, or the manager-reported `internal_url` |
| `command` | An npm/PyPI package run through the image selected by `AGENTAREA_MCP_BASE_IMAGE` (default `agentarea/agentarea-mcp-base:latest`) | `http://mcp-{instance_id}:8080` |

Managed means `docker` or `command`: AgentArea runs the workload. Remote means
`url`: AgentArea holds the credential and governs the call, but the server is
operated by someone else.

### Provisioning is a synchronous call, not an event

For a managed instance, `verify()` in the Python service `POST`s `/instances` to
the Go MCP manager and takes the acknowledgement. The manager creates the
workload and reports the address it provisioned, which is persisted back into
`json_spec.internal_url` so the endpoint is not guessed from a naming
convention.

The Go manager still subscribes to `agentarea.events.mcp.instance.created`, and
deliberately ignores it — acting on the event would race the HTTP path and leave
orphaned config and secrets behind. Provisioning has one owner.

### Liveness is verification, not a status column

There is no `status` column on an instance. Liveness is
`verification.status`, one of `never_attempted`, `in_progress`, `succeeded`,
`failed`, plus a timestamp and a structured error.

Verification is an end-to-end trial run, and its success criterion is the
protocol's own: `tools/list` answered. It takes a row-level lock so a monitor
sweep and a user clicking Verify do not both re-run the expensive path, marks
`in_progress`, releases the lock, and then does the slow work.

For managed instances it polls `tools/list` every 5 seconds with a 5-second
per-attempt timeout, backstopped at 600 seconds. It does not fail on the clock
while the container is alive — a cold `uvx` or `npx` install can legitimately
take minutes — it fails early only when the manager's health endpoint reports
the container in `error`. A `succeeded` verification stores the discovered tool
list on the row as its receipt.

For remote instances there is no provisioning step; verification goes straight
to `tools/list`. Transport selection honours what the registry declared:
`remotes[].type` of `streamable-http` or `sse` is used exactly, with no probing
and no cross-transport fallback. Only for a hand-entered URL, where the
transport is unknown, does it fall back to suffix heuristics — a `/sse` suffix
means SSE only, a `/mcp` suffix means streamable-HTTP with a sibling `/sse`
fallback, and a bare URL tries the URL, then `/mcp`, then `/sse`.

A background monitor sweeps every 30 seconds. It marks any `in_progress`
verification older than 12 minutes as `failed` with
`code: verification_interrupted` — that threshold has to exceed the 600-second
safety deadline so it reaps only rows orphaned by a crashed worker — and
enqueues verification for managed rows still at `never_attempted`, five at a
time.

### One governed endpoint

Every instance is reachable at `/v1/mcp/{instance_id}/mcp`. The proxy:

- resolves the instance and its upstream URL,
- strips the caller's `Authorization` header and injects the instance's own
  outbound credential (OAuth bearer with automatic refresh, API key, or
  configured headers),
- runs each JSON-RPC `tools/call` through the same policy decision point the
  agent loop uses, resolving the workspace and user policy at request time,
- opens a renewable request lease so the control plane can tell an idle instance
  from a busy one.

Downstream servers see only governed traffic, and the credential never leaves
the platform.

An API (OpenAPI) connection has the same address, `/v1/mcp/{connection_id}/mcp`.
There is no upstream MCP server behind it: the platform serves the connection's
operations as tools, and each call is judged, audited, metered and held for
approval exactly as an agent's call to the same operation. A platform-managed
API connection has no such address.

### On-demand start and idle reclaim

An instance row is desired state; the workload behind it is not. The two are
tracked separately, and only the manager owns the second.

Every container-backed call passes through the manager's **demand gateway**,
which serializes cold starts, holds a renewable lease for the lifetime of each
request, and reclaims workloads that have gone idle. Starting is therefore not
conditional on a flag — a call to a dormant instance brings it up.

Runtime state lives in two control-plane tables written only by the manager:

| Table | Holds |
|---|---|
| `mcp_runtime_instances` | `state` (`dormant`, `starting`, `ready`, `reaping`, `failed`), `generation`, `last_used_at`, `last_error` |
| `mcp_runtime_request_leases` | One row per in-flight request, with `expires_at` |

Separating runtime state from the instance row is what makes reclaim safe:
reaping a workload never invalidates discovered tools, never touches
verification, and never asks the platform to re-provision anything. The next
call starts a new generation behind the same instance id.

Two behaviours in the gateway are deliberate and worth knowing. A cold start is
**detached from the caller's request**, because a client that gives up on one
request has not said it no longer wants the workload — when the start inherited
the request context, an abandoned request tore down the deployment it had just
created. And when another caller already holds the lifecycle, the gateway
answers "retry", not "unavailable": nothing failed, and the start this caller
wanted is already running.

Idle reclaim is the one part an operator controls, through
`mcpManager.serverless.enabled` and the durations documented in
[configuration](/self-host/configuration).

### Aggregating several servers

`MCPAggregatorProxy` merges the tools of several instances behind one FastMCP
endpoint, namespacing each tool as `{namespace}__{tool}` and forwarding calls to
the owning member. It is what lets a registered client — a Codex or Claude
harness — connect to a single endpoint and see a curated set of tools drawn from
several servers.

## Why not run MCP servers in the platform process

MCP servers are arbitrary third-party code in arbitrary runtimes: OCI images,
npm packages, PyPI packages. Importing that into the API process means a
dependency conflict is an outage, a crash takes the platform with it, and one
tenant's server shares an address space with another tenant's credentials.
Separating the control plane (the Go manager) from the workloads costs a network
hop and an extra moving part, and buys a blast radius of one container.

## Why not let agents call remote MCP endpoints directly

The direct path is genuinely simpler for `url`-type servers — no proxy, no
credential injection, one fewer hop. It gives up the three things that make the
integration governable. Authorization becomes per-server and unenforceable,
because the decision point is wherever the agent runs. The credential has to
reach the agent's context to be sent. And rotating a token becomes N problems
instead of one, because every agent configuration holds a copy.

## Why verification instead of a status column

A status column is a second copy of a fact the protocol can answer directly, and
a second copy is a thing that goes stale. "Did `tools/list` succeed, when, and
with what error" is one field written by one code path, and it carries its own
receipt: the tool list it discovered. A status column would need a writer for
every transition, and every writer is a place the two can diverge.

The cost is that liveness is only as fresh as the last verification. See the
limits.

## Limits

- **`succeeded` is a past-tense fact.** Nothing re-verifies a healthy instance on
  a schedule. The monitor sweep only picks up rows at `never_attempted` and
  reaps stale `in_progress` rows. A server that goes down after succeeding keeps
  reading `succeeded` until something re-verifies it. `failed` is past-tense
  too: a run gets the stored tool list whatever the last verification found,
  and the call finds out whether the server answers now. A call that never
  reaches the server is waited out like any unreachable service (see
  [Waiting for a service](/concepts/execution/tasks#waiting-for-a-service)).
  An instance with no stored tools gives the run none, and the run's feed shows
  `connection.withheld` with the reason.
- **The tool list is a snapshot.** Tools discovered at verification are stored on
  the row. A server that adds a tool later is not rediscovered until a
  re-verification or an explicit
  `POST /v1/workspaces/{workspace}/mcp-server-instances/{instance_id}/discover-tools`.
- **The proxy is Streamable HTTP only.** An SSE-only server can be verified —
  verification falls back to SSE — but it cannot be served through
  `/v1/mcp/{instance_id}/mcp`.
- **`compound` and `bundle` instance types are not proxied.** The per-instance
  proxy dispatches `url`, `docker`, and `command`. Aggregation is a separate
  endpoint.
- **An interrupted verification blocks re-verification for 600 seconds** unless
  the caller forces it, which is what the user-initiated Verify action does.
- **Governance at the proxy has no task context.** The proxy resolves workspace
  and user policy at request time. A task-scoped policy tightening, which exists
  when the same tool is called from inside a task, is not available on this path.
- **Isolation is the container's.** AgentArea scopes credentials and authorizes
  calls; it does not constrain what a remote server does with a credential once
  the call is made, and a managed container's isolation is whatever the
  substrate provides.

## Related

<Columns cols={2}>
  <Card title="Registry and catalog" icon="plug" href="/concepts/integration/registry-and-catalog">
    Where MCP server specs come from
  </Card>
  <Card title="Bundles" icon="plug" href="/concepts/integration/bundles">
    Installing servers, skills, and agents together
  </Card>
</Columns>
