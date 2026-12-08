---
title: Control plane and data plane
type: concept
description: "AgentArea separates the system that decides what should happen from the system that touches your data."
prerequisites:
  - /concepts/workspaces-projects-resources
related:
  - /concepts/agentic-networks
  - /concepts/sandbox/why-a-sandbox
  - /concepts/execution/durable-execution
  - /concepts/open-core
last_updated: 2026-07-29
---

AgentArea splits into two halves with different jobs and different threat
exposure. The **control plane** decides: it owns workspaces, projects, task
metadata, policy, quotas, routing, and audit records. The **data plane**
executes: it runs commands, holds files, produces artifacts, and touches
plaintext task data.

The split is the reason execution can move into a customer's own network while
the platform stays where it is. It is also the reason certain things are
deliberately awkward — the control plane is not allowed to know a pod name.

## The problem

Agent platforms handle two categories of information that want opposite
treatment.

**Orchestration metadata** — which task belongs to which workspace, what policy
applies, who approved what — is small, needs to be durable and queryable, and
benefits from central management.

**Task payload** — the contents of a file the agent is analysing, the output of a
command, the text a model produced — is large, frequently sensitive, and often
subject to residency requirements that say it may not leave a jurisdiction or a
customer network.

Build these as one system and you get a platform that cannot be adopted by anyone
with a data-residency obligation, because running the orchestrator means handing
over the payload. The alternative most vendors choose is a fully on-premises
installation, which shifts the entire operational burden to the customer.

Separating the planes lets the two halves be hosted differently.

## How AgentArea approaches it

### What each plane owns

| Control plane | Data plane |
|---|---|
| Workspaces, projects, task metadata | Sandbox sessions and process lifecycle |
| Policies, quotas, budgets | Command execution |
| Routing and scheduling decisions | Logs, files, artifacts, snapshots |
| Audit metadata | Object storage |
| Starting agent workflows, recording execution state | Egress policy, LLM provider credentials where residency requires it |

Two constraints keep the boundary honest:

- The control plane **must not depend on pod names, executor URLs, or
  provider-specific sandbox paths**. Depending on any of these would couple it to
  one data-plane implementation and make a customer-hosted data plane impossible.
- Raw stdout, large logs, files, and artifacts **must not enter workflow history
  or control-plane event payloads**. They are written to data-plane storage and
  referenced by handle.

### The request path across the boundary

An agent's shell command is one Temporal activity, `SandboxExec`, scheduled on
the `sandbox` task queue. Only the MCP manager polls that queue:

```mermaid
sequenceDiagram
    participant W as Agent workflow (control plane)
    participant T as Temporal (sandbox queue)
    participant M as MCP manager
    participant P as Sandbox provider (data plane)
    participant O as Data-plane storage

    W->>T: schedule SandboxExec
    M->>T: poll the sandbox queue
    M->>P: place the task's sandbox and run the command
    P->>O: write files and output
    M->>T: complete with exit code and bounded output
    T->>W: activity result
```

The manager admits the command against the execution policy, places it on the
task's sandbox and heartbeats while it runs. A command that never started,
because its sandbox could not be placed or provisioned, fails retryably and
Temporal runs it again; a command cut off after it started is answered as
interrupted and never run twice. Long output stays in the task's files, and
the model reads a summary that names them.

A stream processor's command, which runs outside any workflow, goes to the
manager's synchronous `POST /sandbox/exec`, signed with a workspace-, task- and
body-scoped HMAC token. The manager runs it within the request and answers its
exit code and output, bounded by the byte limits the caller sent.

Neither path calls a pod address: the control plane names a queue or the
manager, and the manager names the sandbox.

### The contract is a protocol, not a URL

What makes a data plane replaceable is that the control plane depends on a set of
operations rather than an address:

create or resume a session · start an execution · read execution status · read
logs by reference · collect artifacts by reference · cancel an execution ·
snapshot and restore a workspace · pause or terminate a session

Any runtime implementing those can be substituted: the AgentArea Kubernetes
warm pool, a customer-hosted manager polling the sandbox queue outbound, or a
provider adapter.
The portable unit is a workspace snapshot, an artifact manifest, and session
metadata. Live process memory is not portable, so a session cannot be migrated
mid-command between runtimes.

### Deployment shapes

| Mode | Control plane | Data plane | Plaintext task data |
|---|---|---|---|
| Hosted | AgentArea | AgentArea | Visible to AgentArea systems |
| Hybrid | AgentArea SaaS: account, billing, project metadata, policy | Customer VPC: workers, the MCP manager and its sandboxes, MCP connectors, object storage, secrets, LLM access | Stays in the customer network |
| Fully self-hosted | Customer | Customer | Customer only |

In hybrid mode the customer's manager connects **outbound** to poll for work. There is
no inbound path from AgentArea into the customer network, which is what makes the
mode deployable behind a firewall without an ingress exception.

## Why not run everything in the customer's network?

Fully self-hosted is supported and is the right answer for some organizations.
It is not the default because it transfers the entire operational burden —
upgrades, Temporal, Postgres, object storage, the authorization service, and the
consequences of misconfiguring any of them — to the customer's team.

The hybrid split exists because the residency requirement is almost always about
the payload, not the metadata. A customer who cannot let file contents leave
their network is usually content for the record "task 91f3 ran and failed policy
check X" to live in a managed control plane. Separating the planes lets that
customer buy an operated platform and still keep the bytes.

## Why a task queue and not a synchronous execute call?

An agent's command is a Temporal activity rather than an HTTP call to the
manager, for three reasons.

**Long work outlives HTTP.** An agent command can run for many minutes. A
synchronous call ties completion to a socket surviving that long, through every
proxy and load balancer between the two planes. An activity heartbeats instead,
and Temporal notices a manager that died.

**It puts payload in the wrong place.** Returning full stdout pulls output through
the control plane, which is the thing the boundary exists to prevent, and lands
large blobs in workflow history. The activity answers bounded output; the rest
stays in the task's files.

**It requires an inbound route.** Calling a manager means addressing it, which
means the control plane knows a URL and the customer network accepts inbound
connections. A task queue inverts this: the manager polls, and the control plane
never learns where it is.

Stream processors are the exception: their commands are short, bounded by the
processor's own timeout, and run through the manager's synchronous
`POST /sandbox/exec`. `AGENTAREA_SANDBOX_EXECUTOR_URL` is not a production
extension point; it is the compose stack's shared executor.

## Limits

- **Hosted mode is not data residency.** If hosted workers, hosted sandboxes,
  or a hosted LLM proxy receive plaintext task data, residency claims do
  not hold. The boundary only helps when the data-plane components are genuinely
  in your environment.
- **Metadata is not nothing.** Task names, file names, artifact paths, policy
  decisions, and audit records live in the control plane by design. If your
  sensitivity extends to identifiers and filenames, the hybrid split is
  insufficient.
- **Processor commands are synchronous.** A stream processor's command runs in
  one `POST /sandbox/exec` request: it is not retried by Temporal, and its
  bounded output passes through the event service.
- **Snapshots bound portability.** Moving between runtimes means restoring a
  workspace snapshot. Anything not captured in the snapshot — running processes,
  in-memory state, unflushed buffers — does not survive.
- **The control plane still schedules.** It decides what runs, so a compromised
  control plane can direct a customer-hosted data plane to execute attacker-chosen
  work. The split protects confidentiality of payload at rest and in transit, not
  integrity of instruction.

## Related

<Columns cols={2}>
  <Card title="Agentic networks" icon="lightbulb" href="/concepts/agentic-networks">
    Why some labels cannot be enforced across this boundary
  </Card>
  <Card title="Why a sandbox" icon="box" href="/concepts/sandbox/why-a-sandbox">
    The threat model on the data-plane side
  </Card>
  <Card title="Durable execution" icon="diagram-project" href="/concepts/execution/durable-execution">
    How the workflow waits without holding a connection
  </Card>
  <Card title="Open core" icon="lightbulb" href="/concepts/open-core">
    Which deployment shapes are commercial
  </Card>
</Columns>
