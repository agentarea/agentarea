---
title: Deploy agents from a folder
type: guide
description: "Describe a team of agents, their connections, skills, policies and schedules as files, and deploy them into a workspace with the CLI."
prerequisites:
  - /concepts/integration/bundles
related:
  - /guides/agents/create-and-configure
  - /guides/agents/attach-skills
  - /guides/triggers/schedule-an-agent
  - /guides/governance/set-a-budget
last_updated: 2026-12-21
---

A bundle folder is a directory with `agentarea.yaml` at its root. That file
names the [bundle](/concepts/integration/bundles) and says which files belong
to it: any number of agents, plus the connections, skills, policies, schedules
and channels they use. `agentarea deploy` installs the folder into one
workspace, and the next deploy updates that same install. Use a folder when the
agents are a project you keep in version control; use the raw bundle document
when you install something someone else published.

## Prerequisites

<Info>
- A running platform and a workspace — see [Run AgentArea locally](/quickstart).
- The `agentarea` CLI, signed in: `agentarea login --api-url=<api>`.
- An active chat model instance in the workspace, which the agents run on.
</Info>

## The entry file

`agentarea.yaml` is the only file with a fixed name and place. Where the other
files live is up to you: each section lists them by glob.

```yaml
# agentarea.yaml
name: acme-content
schema_version: 2
setup:
  model: {label: Model instance, required: true}
  bot_token: {label: Telegram bot token, type: secret, required: true}
defaults:
  model: ${setup.model}
agents: {include: ./agents/*.md, exclude: ./agents/drafts/*}
connections: {include: ./connections/*.yaml}
skills: {include: ./skills/*/}
policies: {include: ./policies/*.yaml}
schedules: {include: ./schedules/*.md}
channels: {include: ./channels/*.yaml}
targets:
  dev: {workspace: acme-dev}
  prod: {workspace: acme, setup: {model: claude-sonnet-5-5}}
```

| Key | Holds | Required |
|---|---|---|
| `name` | The bundle's name in the workspace | Yes |
| `schema_version` | `2`; any other value is refused | Yes |
| `display_name`, `description` | Shown for the bundle | No |
| `setup` | Values asked at deploy, keyed by setup key: `label` (required), `type` (`string`, `secret`, `number`, `boolean`, `select`), `required`, `help`, `default`, `options`, `min`, `max` | No |
| `defaults` | `model`, `reasoning_effort`, `reasoning_max_tokens` and `limits` for every agent that does not set its own | No |
| `targets` | Named workspaces to deploy to, each with its own `setup` values | No |
| `agents`, `connections`, `skills`, `policies`, `schedules`, `channels`, `streams`, `tasks`, `apps`, `projects` | One section per kind of object | At least one |
| `data` | Files the first deploy puts in the workspace — see [starting files](#starting-files) | No |
| `workspace` | `policies` that bind every agent of the workspace — see [workspace policies](#workspace-policies) | No |

Each section is a mapping:

- `include` and `exclude` take a glob or a list of globs, relative to the
  folder: `*` and `?` match within one path segment, `**` across segments.
- Any other key is an object written inline under that key, so a whole bundle
  can live in `agentarea.yaml`. An inline agent takes its prompt as
  `instruction`, an inline schedule as `prompt`.

A file that no `include` selects is not deployed; the plan lists it as
`ignored`. A file two sections select is an error. There is no default glob: an
`agentarea.yaml` without includes or inline objects fails.

Agents, schedules and tasks are Markdown files with YAML front matter.
Connections, policies, channels, streams and projects are YAML files (`.yaml`
or `.yml`). A skill is a
directory holding `SKILL.md`; its glob may name the directory or the
`SKILL.md`. An app is a directory holding `app.yaml` and its pages, named by
its glob the same way; the directory's name is the app's key.

An object's key is the `name` written inside it, not its file name. It matches
`[a-zA-Z][a-zA-Z0-9_-]*`, two objects of the same kind may not share it (an MCP
server and an API connection are both connections, so they may not either), and a
file whose name differs from its `name` gets a warning. Moving a file does not
change the object; changing its `name` does — see
[rename an object](#rename-an-object).

## Steps

<Steps titleSize="h3">
  <Step title="Scaffold the folder">
    ```bash
    agentarea init acme-content
    cd acme-content
    ```

    This writes `agentarea.yaml` with one `model` setup field and an `agents`
    include, and `agents/acme-content.md`. It refuses to overwrite either file.
  </Step>

  <Step title="Write the agents">
    One Markdown file per agent. The front matter is its configuration; the
    body is its system prompt.

    ```markdown
    ---
    name: writer
    description: Writes posts from the editor's brief
    model: ${setup.model}
    skills: [brand-voice]
    connections: [sheets]
    delegates: [publisher]
    limits: {run_usd: 2}
    builtin_tools: {ask_human_form: false}
    ---
    You write posts for Acme from the brief the editor gives you.
    ```

    | Field | Meaning |
    |---|---|
    | `name` | The agent's key. Required |
    | `display_name`, `description` | Shown in the workspace; `display_name` defaults to `name` |
    | `model` | A model instance id, an instance name, or a model name that exactly one active chat instance of the workspace has. A literal or `${setup.<key>}` |
    | `reasoning_effort` or `reasoning_max_tokens` | A reasoning level the model lists, or a token budget. Not both |
    | `client` | The id of a Codex or Claude Code client; the agent's tasks run on the machine the client is bound to ([Run a harness on your machine](/guides/agents/run-a-harness-on-your-machine)) |
    | `toolsets` | Built-in toolsets, such as `agentarea/shell`. An entry is a name, or a mapping of `name` and the toolset's settings |
    | `skills` | Keys of skills of this bundle the agent uses |
    | `connections` | Keys of connections of this bundle the agent calls: MCP servers and API connections alike |
    | `delegates` | Keys of agents of this bundle this agent may hand work to. A delegate's result gives its `task_id`; passing it back continues that task instead of starting a new one. A delegate works in a sandbox of its own, started with a copy of this agent's files and attachments; every file it creates or changes comes back at the same path when it finishes (package caches such as `node_modules` stay with it). If another delegate wrote that path in the meantime, the file comes back as `name (2).ext` and the result says so |
    | `tasks` | Keys of tasks of this bundle this agent may run; each becomes a tool of its own ([Let an agent run it](/guides/triggers/save-a-task#let-an-agent-run-it)) |
    | `limits` | `monthly_<cur>` and `run_<cur>`: the agent's monthly spend cap and the budget of one run. `tasks`: how many times other agents may delegate to it, counted per value of a task metadata key (below) |
    | `builtin_tools` | `ask_human_form: false` switches off the built-in form tool |

    Skills, connections, delegates and tasks are listed on each agent and never
    inherited: `defaults` refuses `skills`, `connections`, `delegates`, `tasks` and `toolsets`,
    so every grant of access is a line in that agent's file. A delegate that
    is not an agent of the bundle, or agents that delegate in a cycle, fail
    the plan. Running a task counts as handing work to the agent that does it.
    A task an agent has in `tasks` goes to another agent in two deploys: first
    without it in that agent's `tasks`, then with the new agent.

    `agentarea/media` generates with an image or a video model, so it takes
    `image_model`, `video_model` or both, each named as `model` is, among the
    workspace's active image or video instances:

    ```yaml
    toolsets:
      - agentarea/files
      - name: agentarea/media
        image_model: ${setup.image_model}
        video_model: veo-3
    ```

    `agentarea/llm` calls the models it lists, so it takes `models`: each entry
    names a chat or decision instance as `model` is, or is a mapping of `name`
    and the budget a call gets unless it sets its own, `reasoning_effort` or
    `reasoning_max_tokens`, and `max_tokens`:

    ```yaml
    toolsets:
      - name: agentarea/llm
        models:
          - gemini-3.8-flash
          - name: gemini-4-argon
            reasoning_effort: high
            max_tokens: 8000
    ```

    `name` and `reasoning_effort` may be `${setup.<key>}`. A level the model
    does not list, or both a level and a budget, blocks the plan; see
    [Platform toolsets](/reference/platform-toolsets).

    On a redeploy the agent's toolset takes the models the file names, and a
    change of any of them, or of an entry's budget, is an update in the plan.

    `agentarea/context` reads and saves the workspace's files. `files` names the
    ones this agent reaches; an entry is a path, to read, or a mapping of `path`
    and `access`, where `write` lets it save there too:

    ```yaml
    toolsets:
      - name: agentarea/context
        files:
          - context/product.md
          - path: prices/
            access: write
    ```

    A folder holds for everything under it, files added later included, and `/`
    is all of them. Without `files` a new agent reaches every file, and a
    redeploy keeps what was chosen in the workspace. You can give only what you
    may read or change yourself. See
    [The file model](/concepts/sandbox/the-file-model#which-files-an-agent-reaches).

    A model name that matches no instance, or several, blocks the plan and
    lists the candidates. `<cur>` in a limit is the deployment's billing
    currency in lower case; another currency blocks the plan. An agent's own
    `limits` key overrides the one from `defaults`, and `null` drops it.
  </Step>

  <Step title="Add connections">
    A connection is an MCP server (`kind: mcp`) or an
    [API connection](#openapi-connections) (`kind: openapi`); `kind` is
    required. One YAML file per connection. Name an MCP server from the
    catalog by its id and give it the credentials it asks for:

    ```yaml
    # connections/sheets.yaml
    kind: mcp
    name: sheets
    display_name: Google Sheets
    catalog: io.github.owner/sheets
    bindings:
      Authorization: "${secret.sheets-token}"
    ```

    A server that is not in the catalog takes `json_spec` instead of
    `catalog`; set exactly one. A `bindings` key is a header for a remote
    server and an environment variable otherwise. Its value is one of:

    | Value | What the server gets |
    |---|---|
    | `${secret.<name>}` | A reference to the workspace secret `<name>`, read each time the server starts. Must be the whole value; you must be the secret's creator or a workspace admin |
    | `${setup.<key>}`, alone or inside a string | The deploy's value, copied into the server's own secret |

    A `command`-type server runs only with `npx`, `uvx`, `uv`, `python`,
    `python3`, `node`, `bunx` or `deno`; any other command shows as
    `unsupported` in the plan and its agents deploy without it.

    A docker or command server runs on AgentArea unless it names one of the
    workspace's [own machines](/guides/mcp/run-servers-on-your-machines) by its
    name, `machine: office-1`, or runs on any of them, `run_on: machines`;
    give one or the other. The plan blocks when the workspace has no machine
    by that name, or several, or you may not use it (only workspace admins
    may), and on a URL server. A redeploy that changes `machine` or `run_on`
    moves the server, which stops and starts there on its next call; the plan
    shows it as an update. A redeploy that gives neither leaves the server
    where it runs, so `run_on: platform` is how a bundle moves one back to
    AgentArea. An export writes the machine's name, `run_on: machines`, or,
    for a machine no bundle can find by its name (revoked, or sharing its name
    with another), `run_on: machine` without one, which the plan refuses until
    you name the machine.

    To give agents a server the workspace already has (one connected by
    hand, or through OAuth), name it and mark it `existing`:

    ```yaml
    # connections/sentry.yaml
    kind: mcp
    name: sentry
    display_name: cx-sentry   # the server's name in the workspace; defaults to name
    existing: true
    ```

    The deploy links that server and never creates, updates or deletes it:
    its credentials stay as they are. It takes no `catalog`, `json_spec`,
    `bindings`, `context_secret`, `machine` or `run_on`. The plan shows it as `already_exists`, and
    blocks when the workspace has no server by that name, or several. The same
    `existing: true` works for an [OpenAPI connection](#openapi-connections).
  </Step>

  <Step title="Add skills">
    ```markdown
    <!-- skills/brand-voice/SKILL.md -->
    ---
    name: brand-voice
    description: Acme's voice. Use it when you write anything a customer reads.
    ---
    Write in Acme's voice: short sentences, no exclamation marks.
    ```

    Agents choose a skill by its `description`, so say there what the skill does
    and when to use it. The plan warns about a skill without one.

    Every text file in the skill's directory installs with it as one skill
    package. A skill directory inside another skill directory is an error.
  </Step>

  <Step title="Add policies">
    A policy in a bundle only tightens, and only for the bundle's own agents.
    A cap above the workspace's ceiling, such as `max_tool_calls_per_turn: 60`
    under a workspace limit of 50, is a blocking issue in the plan that names
    the policy, the field, the value and the ceiling.

    ```yaml
    # policies/publish-approval.yaml
    name: publish-approval
    subject: [writer, publisher]
    target: "tool:publish_post"
    effect: approval
    ```

    `subject` is required: an agent key, a list of agent keys, or `"*"` for
    every agent of the bundle. A single agent, or a list of one, keeps the
    policy's `name` as its key. A list of several or `"*"` becomes one policy
    per agent, keyed `<name>-<agent>`. `subject: workspace` and `effect: allow`
    are refused here: a rule for the whole workspace, or one that loosens, is a
    [workspace policy](#workspace-policies). The other fields are `params`,
    `condition`, `priority`, `enabled`, `message` and `approvers`.

    A spend cap takes its scope in `params`, here one model for each run:

    ```yaml
    # policies/argon-run-cap.yaml
    name: argon-run-cap
    subject: writer
    target: spend
    effect: cap
    params: {amount_usd: "2.00", period: run, model: gemini-4-argon}
    ```

    `tool: llm_call` in place of `model` caps what the agent spends through
    `agentarea/llm`; see [budgets and quotas](/concepts/governance/budgets-and-quotas).

    #### Who approves

    An `approval` policy may name who approves its calls:

    ```yaml
    # policies/telegram-approval.yaml
    name: telegram-approval
    subject: lead
    target: "tool:conn:telegram:*"
    effect: approval
    approvers: [alice@acme.com, user:3f2b7c1e-8a4d-4e5f-9b6a-1c2d3e4f5a6b]
    ```

    `tool:task:<key>` names a task of the bundle: the rule holds the agent's tool
    for it, and the step that runs it when the agent's task is made of steps.

    Each approver is an email or `user:<id>` of a member of the workspace the
    bundle deploys into; one who is not a member blocks the plan. Without
    `approvers`, anyone who may act on the run approves. `approvers` on another
    effect is an error, and so is setting both `approvers` and
    `params.approvers`. The plan shows each agent's approvals in its row, such
    as `approval tool:conn:telegram:* by alice@acme.com`, with a workspace
    policy's marked `(workspace)`.

    An agent's `limits` and `builtin_tools` install policies too, keyed
    `<agent>-monthly-cap`, `<agent>-run-cap`, `<agent>-tasks-limit` and
    `<agent>-no-ask-human-form`.

    `limits.tasks` caps the delegations to the agent. A delegation counts
    when the agent's task starts, against the value the parent task's
    metadata (the `metadata` an API caller sets on the task) has for `per`.
    A delegation past the cap does not start, and the delegating agent reads
    `message`. A task whose metadata lacks `per`, or `plan` when `max` is by
    plan, does not start either:

    ```yaml
    limits:
      tasks:
        per: billingUserId        # the metadata key a count belongs to
        period: month             # month (calendar, UTC) or forever
        plan: plan                # the metadata key naming the plan
        max: {free: 1, basic: 3, pro: 10}   # or one number, without plan
        message: The estimates of this plan are used up.
    ```
  </Step>

  <Step title="Add schedules and channels">
    A channel names the agent it runs with `agent`, the agent's key. A
    schedule runs either an agent with a prompt or a
    [saved task](#saved-tasks).

    ```markdown
    <!-- schedules/mwf-posts.md -->
    ---
    name: mwf-posts
    agent: writer
    cron: "0 9 * * 1,3,5"
    timezone: Europe/Berlin
    enabled: true
    ---
    Write today's post from the latest brief.
    ```

    ```yaml
    # channels/inbox.yaml
    name: inbox
    type: telegram
    agent: lead
    bindings:
      bot_token: "${setup.bot_token}"
    enabled: true
    ```

    A schedule's body is the prompt the agent is given. It takes either
    `cron` or `on`, which runs it on a stream's events instead — see
    [streams](#streams-and-stream-triggers). Leave `enabled` out and the
    schedule or channel installs disabled — see
    [schedule an agent](/guides/triggers/schedule-an-agent).

    To run a saved task instead, name it with `task` and leave the body
    empty:

    ```markdown
    <!-- schedules/monday.md -->
    ---
    name: monday
    task: weekly-report
    cron: "0 9 * * 1"
    parameters: {week: last}
    ---
    ```

    | Field | Meaning |
    |---|---|
    | `task` | A task key of this bundle, or the name of a saved task that already exists in the workspace |
    | `agent` | Optional with `task`; if given, it must be the task's agent |
    | `parameters` | Passed to every run as the task's parameters; allowed only with `task` |

    A schedule needs exactly one of `agent` with a prompt, or `task`. A body
    next to `task` is an error: the prompt is the task's. `task` works with
    `cron` and with `on`. The plan shows such a schedule as, for example,
    `cron '0 9 * * 1' (UTC), enabled=False; runs task weekly-report`.
  </Step>

  <Step title="Preview the plan">
    ```bash
    agentarea deploy . --dry-run
    ```

    The CLI sends every text file of the folder except dotfiles, dot
    directories (`.agentarea/`, `.git/`) and `node_modules`, capped at 5MB,
    and prints the plan without writing anything:

    ```text
    Creates bundle acme-content
    Agents:
      agent      skills       connections  delegates  approvals
      lead       none         none         writer     none
      writer     brand-voice  sheets       publisher  approval tool:publish_post by anyone who may act on the run
      publisher  none         none         none       approval tool:publish_post by anyone who may act on the run
    Create:
      agent       lead
      agent       writer
      agent       publisher
      mcp         sheets
      skill       brand-voice
      channel     inbox
      policy      publish-approval-writer
      policy      publish-approval-publisher
      policy      writer-run-cap
      policy      writer-no-ask-human-form
      automation  mwf-posts
    ```

    The first line says whether the deploy creates the bundle or updates one,
    and for an update who deployed it last and from which git commit. The
    table shows what each agent can reach and who approves its calls. Every
    object is then tagged
    `create`, `update`, `unchanged`, `orphaned`, `changes not applied`,
    `already exists` or `unsupported`, followed by issues. A blocking issue
    stops the deploy; a warning does not.

    For CI, `agentarea deploy . --plan-json` prints the plan as JSON and
    exits 1 on a blocking issue, 0 otherwise, without asking anything. A policy
    check such as Conftest can read it.
  </Step>

  <Step title="Deploy">
    ```bash
    agentarea deploy . --set model=claude-sonnet-5-5 --set bot_token=123:abc --workspace acme
    ```

    `--set key=value` gives one setup value; repeat it per field. A terminal
    asks for a required value that is missing; elsewhere the deploy stops.
    Without `--yes` the CLI shows the plan and asks before it installs.
    `--workspace` can be saved once with `agentarea workspace use acme`.

    The install carries out exactly the plan you confirmed. If someone
    deployed the bundle in between, it refuses with `Someone deployed this
    bundle after the plan was made; run deploy again to see the new plan.` and
    writes nothing.
  </Step>
</Steps>

## Streams and stream triggers

A stream collects events from its sources, and a schedule with `on` runs an
agent on them. One YAML file per stream:

```yaml
# streams/errors.yaml
name: errors
display_name: Production errors
sources:
  - type: sentry
    credentials:
      client_secret: "${secret.sentry-client-secret}"
processors:
  - code: |
      def process(event):
          if event["kind"].startswith("issue."):
              return [{"stream": "triage", "kind": event["kind"], "data": event["data"]}]
          return None
    outputs: [triage]
forwards:
  - outputs: [audit]
```

| Field | Meaning |
|---|---|
| `name` | The stream's key |
| `display_name` | The stream's name in the workspace; defaults to `name` and cannot change on redeploy |
| `sources` | Each with a source `type` the workspace offers (`GET /v1/workspaces/<workspace>/streams/source-types`), `kind` (`webhook`, the default, or `poll`), `config`, and `credentials` |
| `processors` | Each with `code`, `outputs` (streams it writes into) and an optional `filter` |
| `forwards` | Each with `outputs` and an optional `filter`: events copied as they are |

A credential is `${secret.<name>}` or a value that references
`${setup.<key>}`; a literal credential blocks the plan. An output names a
stream of this bundle by key or a stream of the workspace by name; anything
else, or streams writing into each other in a cycle, blocks. If the workspace
already has a stream with this `display_name`, the deploy reuses it instead of
creating one.

A redeploy adds, changes and removes only the sources, processors and forwards
the bundle itself declared. One added to the stream in the workspace, by a
person or an agent, stays.

```markdown
<!-- schedules/triage-error.md -->
---
name: triage-error
agent: lead
on: {stream: triage, mode: each}
enabled: true
---
Triage the error in the event and say who should fix it.
```

`on.stream` is a stream key of the bundle or a workspace stream name, and
`on.filter` an optional event filter. `on.mode` says how it fires: `each` runs
the agent once per event, `digest` once per `on.batch` window
(`{window: 1d}`, `{max_events: 50}` or both, whichever comes first), to sum up
the events of a period. A new schedule on a stream states it and the plan
blocks one that does not; a redeploy that leaves it out keeps the trigger
firing as it does. A summary at fixed times is a `cron` schedule. See
[collect events into a stream](/guides/triggers/collect-events-into-a-stream)
and [transform a stream with a processor](/guides/triggers/transform-a-stream-with-a-processor).

## OpenAPI connections

An OpenAPI connection gives agents the operations of an HTTP API as tools.
It is a connection with `kind: openapi`, one YAML file per API, and an agent
lists the keys it calls under `connections` with its MCP servers.

```yaml
# connections/crm.yaml
kind: openapi
name: crm
display_name: CRM
base_url: https://crm.example.com/api
spec_url: https://crm.example.com/openapi.json
headers:
  Authorization: "${secret.crm-token}"
```

| Field | Meaning |
|---|---|
| `kind` | `openapi`. Required |
| `base_url` | Where requests go. Required |
| `spec_url` or `spec` | The OpenAPI document, by URL or inline; exactly one |
| `headers`, `query`, `variables` | Values sent with every call: a literal, `${setup.<key>}`, or `${secret.<name>}` alone |
| `description` | Shown in the workspace |

A header that carries credentials must be `${secret.<name>}` or reference a
setup field. `base_url` and `spec_url` may not read a secret.

<Warning>
A `${secret.<name>}` value is copied into the connection when you deploy.
Rotating the workspace secret does not reach the connection until you deploy
again.
</Warning>

A connection the workspace already has is linked by name with
`kind: openapi` and `existing: true` and nothing else, as for an MCP server:
`name: checko` and `existing: true` give agents listing `connections: [checko]` the workspace's
`checko` connection, unchanged.

## Saved tasks

A saved task is a prompt for one agent that you run on demand. One Markdown
file per task; the body is the prompt.

```markdown
<!-- tasks/weekly-report.md -->
---
name: weekly-report
agent: lead
parameters: {period: week}
acceptance: {agent: reviewer, repairs: 2}
---
Write the weekly pipeline report.
```

`agent` is required and must be an agent of the bundle; an empty body is an
error. The deploy saves the task; it does not run it. A schedule can run it
with [`task`](#steps). See
[save a task and run it again](/guides/triggers/save-a-task).

`connections` is optional: connections of the bundle, by key, that the agent has
in runs of this task only, beside its own. Write the key alone, or with the tools
of an MCP server or the operations of an API connection it may call. A step with
an `agent` and a `prompt` takes the same field.

```yaml
connections:
  - billing
  - telegram: [send_message]
```

`acceptance` is optional and names an agent of the bundle, by key, that checks
the result of every run of the task. `repairs` (0 to 5, 2 when left out) says
how many times the result may go back to be fixed.

- The checking agent gets the task, the reported result and a copy of the
  task's files. Nothing it changes comes back. It ends its reply with
  `{"pass": true or false, "notes": "..."}`.
- Put what to check in its instructions or skills. The agent doing the task
  knows from the start that there is a check, and gets the notes of a result
  that did not pass. A later check is told the notes of the earlier ones.
- When the repairs run out, or the check gives no verdict, the task is blocked
  and waits in the inbox.
- Once someone of the workspace writes into the finished or stopped task, the
  answer to them is not checked. An answer to a customer still is: to whoever
  writes in a channel, and in a task an app started with an `end_user_id`. The
  checking agent is told what the customer wrote, and `repairs` starts over.
- The checking agent must run on the platform, not on a Codex or Claude Code
  client. The agent doing the task may run on either.

`steps` makes a task out of several. They do the work, and what the last ones
give is the task's result; the body of the file is the goal every step is told.
A step is an agent of the bundle and its `prompt`, or another task of the bundle.

```markdown
<!-- tasks/market-report.md -->
---
name: market-report
agent: lead
steps:
  - collect-sources
  - {task: analyse-prices, after: [collect-sources]}
  - key: reviews
    agent: analyst
    prompt: Analyse what buyers say in the reviews.
    after: [collect-sources]
  - key: report
    agent: writer
    prompt: Write the report from the two analyses.
    after: [analyse-prices, reviews]
---
A market report for the sales team, two pages at most.
```

Here `collect-sources` runs first, the two analyses run at the same time after
it, and `report` ends the task. Without `report` the two analyses would be the
result. `agent` is whose task it is: it answers messages into the task and
revises a result that the task's `acceptance` sent back.

- A step with an `agent` needs a `key` and a `prompt`, and may have `parameters`
  and `acceptance`, as a task does.
- A step with a `task` runs that task, which has no steps of its own. Its key is
  the task's; set `key` to use one task twice.

See
[tasks made of steps](/guides/triggers/save-a-task#tasks-made-of-steps).

## Apps

An app is a screen over the bundle's connections, or a small table with its own
data. Its files are the ones [an agent publishes](/guides/mcp/build-an-app),
kept in the folder.

```text
apps/pulse/
  app.yaml
  index.html
```

```yaml
# apps/pulse/app.yaml
name: Shop pulse
about: Orders and errors of the day
uses:
  crm:
    why: Shows today's orders
    read: [listOrders]
  agentarea:
    why: Shows what the agents did
    read: [runs_list]
```

```yaml
# agentarea.yaml
apps: {include: ./apps/*/}
```

- A name in `uses` is the key of a connection of the bundle, so one app works in
  every workspace the bundle is deployed to. For a connection the workspace
  already has, declare it with `existing: true`. `agentarea` is the workspace
  itself.
- A redeploy publishes a new version only when the app's files or its
  connections changed. The app keeps its address, its pins and its data.
- The app's directory is its name in its link: `apps/pulse` opens at
  `/w/<workspace>/apps/pulse/open`, or `pulse-2` when the workspace already has a
  `pulse`.
- A connection that nobody has signed in to yet gives a warning: the app shows
  nothing from it until somebody does.
- The app belongs to whoever deploys it. List it under `apps` of a project to
  open it to the project's members.
- An app published from a chat is not taken over: the deploy makes a new one.
- To take an app out, delete it in the workspace after you remove its directory.

## Projects

A project groups agents, connections, skills and apps of the bundle by key.

```yaml
# projects/sales.yaml
name: sales
display_name: Sales
description: Everything the sales team uses
instructions: Prefer the CRM over spreadsheets.
agents: [lead, writer]
connections: [sheets]
skills: [brand-voice]
apps: [pulse]
```

`instructions` is the project's `AGENTS.md`: what every agent working in the
project is told after its own role and skills. Put facts about the organization
there or in files it points to, not in each agent.

A key that is not an object of this bundle blocks the plan. A redeploy
changes only the members the bundle added; members added to the project in
the workspace stay.

A project sits inside another project of the bundle with `parent`, so a team
can keep one folder for the company and one inside it per function:

```yaml
# projects/acme.yaml
name: acme
display_name: Acme
```

```yaml
# projects/sales.yaml
name: sales
display_name: Sales
parent: acme
agents: [lead]
```

The parent is created first whatever the file order. A parent that is not a
project of the bundle, or a project inside itself, blocks the plan. A redeploy
moves the project only when the bundle names a parent now or did on the last
deploy; a project moved by hand under no parent stays where it was put.

Names are the bundle's own: two bundles in one workspace may each have an
agent `ceo` or a skill `seo-writer`, and each deploy updates only its own. A
stream is the exception: the workspace holds one stream per name.

## Starting files

A skill says how to do the work; the facts it works on, such as the companies
to watch, change every week and belong in the workspace's files. `data` puts
the first version of them there:

```yaml
# agentarea.yaml
data: {include: ./data/**}
```

```text
data/
  competitors/
    acme.md
    globex.md
```

`data/competitors/acme.md` becomes `competitors/acme.md` in the workspace's
files. From then on the file belongs to the workspace: people and agents edit
it there, and no deploy writes it again, not even after it was deleted. A path
the workspace already holds is left as it is, and the plan says so. A file
added to `data/` later is put in place by the next deploy.

The files are text, live under `data/`, and cannot go into a project's folder
(`projects/`). To follow one more company, add a file in the workspace; nothing
has to be deployed.

## Workspace policies

A workspace policy binds every agent in the workspace, not only the bundle's,
and may use any effect, `allow` included. They live under `workspace` in
`agentarea.yaml`:

```yaml
# agentarea.yaml
workspace:
  policies: {include: ./workspace/*.yaml}
```

```yaml
# workspace/allow-search.yaml
name: allow-search
target: "tool:web_search"
effect: allow
```

A workspace policy has no `subject`. Its fields are `target`, `effect`,
`params`, `condition`, `priority`, `enabled`, `message`, `billing_currency`
and, for `approval`, [`approvers`](#who-approves). Only a workspace admin may deploy one; for anyone else
the plan blocks. The plan lists them in their own block,
`Workspace policies (apply to every agent)`, before the objects.

## Deploy to several workspaces

Each environment is its own workspace. Name them under `targets:` and pick one
with `--target`:

```bash
agentarea deploy . --target prod --yes
```

The deploy runs in the target's `workspace` with its `setup` values; a
`--set` for the same key still wins. An unknown target, `--target` without a
`targets:` section, or a `--workspace` that names another workspace is an
error. Secrets and connections are resolved in the target workspace, never
copied between them.

## Which bundle a deploy updates

After a deploy the CLI records the install in `.agentarea/deployments.json`,
one entry per API URL and workspace:

```json
{
  "version": 1,
  "deployments": [
    {
      "api_url": "https://api.agentarea.ai",
      "workspace": "acme",
      "install_id": "6f1c2a9e-1d0b-4b8e-9c55-2f3b8d7e4a10",
      "name": "acme-content",
      "deployed_at": "2026-11-22T10:00:00.000Z"
    }
  ]
}
```

The next deploy to that API and workspace updates the install by this id, so
changing `name` in `agentarea.yaml` renames the bundle instead of creating a
second one. The file holds no secrets. Commit it if your team and CI should
deploy into the same bundle; without it, name the bundle explicitly:

| Source | Wins over |
|---|---|
| `--into <bundle>` (install id or name) | everything below |
| `AGENTAREA_BUNDLE_ID` | the file |
| the entry in `.agentarea/deployments.json` | — |

With none of them, the deploy creates the bundle when its name is free. When a
bundle of that name already exists, it never deploys into it silently: a
terminal asks, naming who deployed it last and when, and a non-interactive run
stops until you pass `--into <name>`.

<Warning>
A copied folder that keeps `.agentarea/` updates the original bundle. The
plan's first line names the bundle it updates; read it before you confirm.
</Warning>

## What a redeploy changes

- An object this bundle created is updated in place when its file or a
  `--set` value it uses changed, and left alone otherwise.
- An MCP server this bundle created is updated in place: its spec, its
  environment and its headers. A secret binding you do not pass again keeps
  the value already stored. Every redeploy starts re-discovering each server's
  tools and returns without waiting for it, since a server that has to start
  can take longer than the request. The result shows `tools are being
  re-discovered`; the server's page shows the tools it found, or why discovery
  failed.
- An MCP server cannot switch between `catalog` and `json_spec`, change its
  catalog id, or change transport (for example from `docker` to `url`) on
  redeploy. The plan blocks with `give it a new key`: change the server's
  `name`, without `renamed_from`, and the deploy creates a new server.
- A stream cannot change its `display_name`, and a schedule cannot switch
  between `cron` and `on` or move to another stream, on redeploy. The plan
  blocks with `give it a new key`. A schedule can switch between running a
  prompt and running a saved task in place, on the same trigger.
- An OpenAPI connection reads a `${secret.<name>}` value when you deploy and
  stores a copy. After rotating that workspace secret, redeploy so the
  connection gets the new value.
- **Removing a file does not delete what it created.** The object shows as
  `orphaned` and keeps running; removing it is a manual step.
- Nothing is matched by name. An agent or server that only carries the same
  name, made by hand, is not this bundle's, and the deploy creates its own.
- A redeploy does not ask for a secret again. Pass a `--set` only for a value
  an object needs for the first time or one you are replacing.
- A deploy that fails partway removes what it created before the failure;
  running the same command again finishes the job.

## Rename an object

An object is identified by its key, so a changed `name` alone deploys a new
object and leaves the old one `orphaned`. To keep the object, set
`renamed_from` to its old key in the same file:

```markdown
---
name: copywriter
renamed_from: writer
---
You write posts for Acme from the brief the editor gives you.
```

These kinds take `renamed_from`: agents, connections, skills (in `SKILL.md`),
OpenAPI connections, policies, workspace policies, schedules, channels,
streams, tasks and projects. An app has no `renamed_from`: renaming its
directory deploys a new app. The plan shows the object as an update with
`renamed writer → copywriter`, and whatever referred to the old key — another
agent's `delegates`, a schedule's `agent`, a policy's `subject` — follows the
new one. A `renamed_from` that the last install does not have is a warning, and
the object is created new. Two objects claiming one old key, or an old key the
bundle still declares, block the plan. Once the rename is deployed,
`renamed_from` can be removed.

## Organization folder

An organization folder deploys several bundles, each into its own workspace,
with one command. Its root holds an `agentarea.yaml` with `teams:` instead of
bundle sections: a file with `teams:` describes an organization, a file with
`agents:` and the other sections describes a bundle, and one file cannot be
both. Each team is a bundle folder as above, with its own `agentarea.yaml` and
its own `.agentarea/deployments.json`.

```text
acme/
├── agentarea.yaml   name, teams, shared, links
├── shared/      connections/telegram.yaml  skills/brand-voice/SKILL.md
├── marketing/   agentarea.yaml  agents/writer.md
└── sales/       agentarea.yaml  agents/closer.md
```

```yaml
# acme/agentarea.yaml
name: acme
schema_version: 1
teams:
  marketing: {workspace: acme-marketing}
  sales: {workspace: acme-sales, path: teams/sales}
shared: {include: ./shared/**}
links:
  - {from: sales/closer, to: marketing/writer}
```

| Key | Holds | Required |
|---|---|---|
| `name` | The organization's name | Yes |
| `schema_version` | `1` | No |
| `teams` | Each team's `workspace` slug, and `path`, its folder (default: the team name) | Yes |
| `shared` | `include` and `exclude` globs selecting org-level files that teams may use | No |
| `links` | Delegation between agents of different teams, as `<team>/<agent>` | No |

A team uses a shared file by including it under the path it has from the
organization root, as if the file sat in the team folder:

```yaml
# sales/agentarea.yaml
connections: {include: [./connections/*.yaml, ./shared/connections/telegram.yaml]}
skills: {include: ./shared/skills/*/}
```

The CLI copies only the shared files a team's includes select into that
team's upload, a skill with its whole directory. A team folder that already
has a file at the same path is an error.

```bash
agentarea init --org acme              # the organization agentarea.yaml and one team folder, main/
agentarea deploy acme --dry-run        # one plan per team
agentarea deploy acme --yes            # install every team
agentarea deploy acme --only-team sales
agentarea deploy acme --plan-json      # {"<team>": <plan>, ...}
```

`deploy` analyzes every team against its workspace, prints the plans grouped
by team, and asks once for all of them. It then installs team by team and
stops at the first failure, naming the teams it installed and the ones it did
not. A blocking issue in any team stops the deploy before anything is
installed. `--set` gives each team the values its own `setup` declares; a key
no team declares is an error. `--workspace` and `--target` are refused, since
`teams:` sets each team's workspace. `--into` and `AGENTAREA_BUNDLE_ID` work
only together with `--only-team`.

<Warning>
`links` are printed in the plan as `not applied yet`: cross-team delegation is
not deployed. Each team is installed as a separate bundle in its own
workspace.
</Warning>

## Verify

```bash
agentarea agents list --workspace acme
```

lists the bundle's agents. To confirm one runs, submit a task against its id —
see [start a task](/guides/tasks/start-a-task).

## Troubleshooting

<AccordionGroup>
  <Accordion title="Deploy fails with No agentarea.yaml">
    The folder root has no `agentarea.yaml`. Run `agentarea init <dir>`, or
    deploy the folder that holds the entry file.
  </Accordion>
  <Accordion title="A file was not deployed">
    No `include` selects it, and the plan lists it as `ignored`. Widen the
    section's glob, or check that an `exclude` does not match it.
  </Accordion>
  <Accordion title="Deploy stops: the bundle already exists">
    Another install has this bundle's name and the folder does not say to
    deploy into it. Pass `--into <name>` if it is yours; otherwise change
    `name` in `agentarea.yaml`.
  </Accordion>
  <Accordion title="The bundle this folder deploys into no longer exists">
    The install in `.agentarea/deployments.json` was deleted. A terminal offers
    to create it again; in CI, remove the entry or pass `--into <bundle>`.
  </Accordion>
  <Accordion title="The plan blocks on an agent's model">
    The name matches no active chat model instance, or several. Use the
    instance's id, or a name only one instance has.
  </Accordion>
</AccordionGroup>

## Related

<Columns cols={2}>
  <Card title="Bundles" icon="plug" href="/concepts/integration/bundles">
    The document a folder loads into, and why it is portable by key
  </Card>
  <Card title="Create and configure an agent" icon="robot" href="/guides/agents/create-and-configure">
    Build an agent over the API instead of from files
  </Card>
  <Card title="Schedule an agent" icon="plug" href="/guides/triggers/schedule-an-agent">
    Turning on the schedules a folder installs disabled
  </Card>
  <Card title="Set a budget" icon="scale-balanced" href="/guides/governance/set-a-budget">
    The caps an agent's limits and a cap policy install
  </Card>
</Columns>
