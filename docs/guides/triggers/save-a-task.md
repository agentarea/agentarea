---
title: Save a task and run it again
type: guide
description: "Save what you ask an agent once, run it on demand, and point a trigger at it."
prerequisites:
  - /concepts/integration/triggers
related:
  - /guides/triggers/schedule-an-agent
  - /guides/tasks/debug-a-failed-task
  - /concepts/integration/triggers
last_updated: 2026-12-22
---

A saved task is the description of a task — the agent, what it is asked, and
the parameters — kept so it can be run again. It runs on demand, and a trigger
can point at it instead of carrying its own text. Every run records the saved
task it came from in `provenance.task_definition_id`. In the app they are under
**Saved tasks**.

## Prerequisites

<Info>
- An agent with a working model in the workspace.
- Permission to run that agent. Running a saved task is a run of its agent, so
  it needs `execute` on the agent; saving one does not.
- An access token, exported as `AGENTAREA_TOKEN`, the API base URL as
  `AGENTAREA_URL`, and the workspace slug as `WORKSPACE`.
</Info>

## Steps

<Steps titleSize="h3">
  <Step title="Save the task">
    ```bash
    curl -X POST "$AGENTAREA_URL/v1/workspaces/$WORKSPACE/task-definitions/" \
      -H "Authorization: Bearer $AGENTAREA_TOKEN" \
      -H "Content-Type: application/json" \
      -d '{
        "name": "Release notes",
        "agent_id": "<agent-id>",
        "description": "Summarise the pull requests merged yesterday.",
        "parameters": {"model_override": "<model-id>"}
      }'
    ```

    `name` is 1–255 characters, `description` is what the agent is asked and
    must not be blank, and the agent must exist in the workspace. `parameters`
    take the same keys as a task's; `delivery_address` and `session` are
    refused, as on a task.
  </Step>

  <Step title="Run it">
    ```bash
    curl -X POST "$AGENTAREA_URL/v1/workspaces/$WORKSPACE/task-definitions/$DEFINITION_ID/run" \
      -H "Authorization: Bearer $AGENTAREA_TOKEN" \
      -H "Content-Type: application/json" \
      -d '{"parameters": {"day": "2026-10-19"}}'
    ```

    The body is optional; its `parameters` are merged over the saved ones for
    this run only. The agent is asked the description with a `Parameters:`
    block under it, one `- name: value` line per parameter; keys the platform
    reads itself (`model_override`, `reasoning_effort`, `files`, `session` and
    the like) are not listed. The response is the task, as `POST .../agents/{id}/tasks/sync`
    returns it. The run belongs to the caller: `provenance.origin_type` is
    `user` and `provenance.source_identity` is `user:<your id>`. A caller
    without `execute` on the agent gets `403` and nothing starts.
  </Step>

  <Step title="Point a trigger at it">
    Pass `task_definition_id` when creating or updating a trigger of the same
    agent. Each firing then asks the saved task's text with its parameters, in
    place of the trigger's own `task_parameters`, so a cron trigger needs no
    `text` of its own:

    ```bash
    curl -X POST "$AGENTAREA_URL/v1/workspaces/$WORKSPACE/triggers/" \
      -H "Authorization: Bearer $AGENTAREA_TOKEN" \
      -H "Content-Type: application/json" \
      -d '{
        "name": "daily-release-notes",
        "agent_id": "<agent-id>",
        "trigger_type": "cron",
        "cron_expression": "0 9 * * 1-5",
        "task_definition_id": "<definition-id>"
      }'
    ```

    A saved task of another agent, or of another workspace, is refused with
    `400`. Send `"task_definition_id": null` on an update to go back to the
    trigger's own text.
  </Step>
</Steps>

## Verify

Every task started from it carries the saved task's id:

```bash
curl -s "$AGENTAREA_URL/v1/workspaces/$WORKSPACE/tasks/" \
  -H "Authorization: Bearer $AGENTAREA_TOKEN" \
  | jq '[.[] | select(.provenance.task_definition_id == "<definition-id>") | {id, status, origin: .provenance.origin_type}]'
```

<Check>
A run you started reads `origin: "user"`; one a trigger fired reads
`origin: "trigger"`, with the trigger in `provenance.origin_id`.
</Check>

## Give the task its own connections

A saved task takes connections as any task does, whether it is run by hand, by a
trigger, by another agent or as a step:

```json
{"parameters": {"connections": [
  {"id": "<telegram-connection-id>", "allowed_tools": ["send_message"]},
  "<billing-api-connection-id>"
]}}
```

The agent has them in runs of this task only, beside its own. `allowed_tools`
lists the tools of an MCP server or the operations of an API connection; without
it the whole connection is given. Whoever the run is started by must be allowed
to use each one. A step with an agent and text of its own takes the same
`parameters`.

## Let an agent run it

Open the agent's settings, **Team**, and add the task under **Saved tasks**, or
add it to the agent's `tools`:

```json
{"type": "task", "name": "Draft post", "settings": {"task_definition_id": "<saved-task-id>"}}
```

The agent gets a tool of its own for the task. It says in a message what this run
is about, waits, and reads the result. The task keeps its text, parameters,
steps and acceptance check. The run is a subtask: it works on a copy of the
agent's files, delivers what it leaves under `outputs/`, and spends the agent's
budget. The result gives a `task_id`; passing it back goes on with the same run.

- **Permission.** Whoever adds the task needs `execute` on the agent that runs it.
  The task's steps and check run on the grant of whoever started the outer run.
- **Approval.** Turn on **Ask a person before each run**, or write a policy on
  `tool:task:<saved-task-id>`.
- **Waiting for a person.** When the task is made of steps and one waits for
  approval, the agent waits with it, for seven days at most.
- **While an agent has it**, the task cannot be deleted or given to another agent.

## Tasks made of steps

A task can be made of `steps`, each done by the agent it names. A step lists the
steps it comes `after`; steps that wait for nothing unfinished run at the same
time. The task ends when all of them are done, and its result is what the last
steps gave: the ones no other step comes after.

```bash
curl -X POST "$AGENTAREA_URL/v1/workspaces/$WORKSPACE/task-definitions/" \
  -H "Authorization: Bearer $AGENTAREA_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Market report",
    "agent_id": "<lead-agent-id>",
    "description": "A market report for the sales team, two pages at most.",
    "steps": [
      {"key": "sources", "agent_id": "<researcher-id>", "description": "Collect the sources."},
      {"key": "prices", "agent_id": "<analyst-id>", "description": "Analyse the prices.", "after": ["sources"]},
      {"key": "reviews", "task_definition_id": "<analyse-reviews-id>", "after": ["sources"]},
      {"key": "report", "agent_id": "<writer-id>", "description": "Write the report.", "after": ["prices", "reviews"]}
    ]
  }'
```

Here `report` is the last step, so the task's result is the report. A closing
step is optional: without it the task ends with both analyses, each under the
name of its step.

`description` is the goal of the whole task, which every step is told. `agent_id`
is whose task it is. That agent does none of the steps' work; it starts only when
the task's acceptance check sends the result back, or when someone writes into the
task, and it knows what the steps gave.

A step is one of two things:

- **An agent and what it is asked**: `agent_id` and `description`, with optional
  `parameters` and `acceptance`, as on a saved task.
- **A saved task**: `task_definition_id`. It brings its own agent, text,
  parameters and check, and is read when the run starts.

The task does not have to be saved. Send the same `steps` when you start one:

```bash
curl -X POST "$AGENTAREA_URL/v1/workspaces/$WORKSPACE/agents/<lead-agent-id>/tasks/sync" \
  -H "Authorization: Bearer $AGENTAREA_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "description": "What buyers pay and what they say.",
    "steps": [
      {"key": "prices", "agent_id": "<analyst-id>", "description": "Analyse the prices."},
      {"key": "reviews", "agent_id": "<analyst-id>", "description": "Analyse the reviews."}
    ]
  }'
```

- **What a step knows.** Its own text and parameters, the text of the whole
  task with this run's parameters, the results of the steps in its `after`, and
  the files the finished steps left under `outputs/`. A result passed on is cut
  at 20,000 characters and one that ends the task at 60,000, less when a task has
  many, so put long material in files.
- **Checks.** A step with an acceptance check is checked before the steps after
  it start. A check on the task itself judges the whole result; when it sends the
  result back, the task's agent revises it.
- **Permission.** Whoever saves or runs the task needs `execute` on every step's
  agent, and on the agents that check them when they save or start them. For a trigger, that is whoever created it.
- **Budget.** The steps spend the task's budget. Each gets an equal share of what
  is left, counting the steps still to come and, when the task has one, its check;
  what a step does not spend goes back.
- **Approval.** An `approval` policy on `tool:task:<saved-task-id>` or
  `tool:agent:<agent-id>` holds that step until a person decides. It is the
  policy of the agent whose task it is, or of the workspace. The task waits in the
  Inbox with the results of the steps before, whatever started it, while steps that
  do not depend on the held one go on. A comment left when approving is added to
  what the step is asked. A refusal fails the task; a retry asks again. `deny` on
  the same names fails the task before the step starts.
- **When a step fails.** Steps already running finish, no other step starts, and
  the task fails with the reason. A retry runs only the steps that are left.
- **When you stop the task.** Its running steps stop too. A stopped task cannot be
  retried: a message into it goes to the task's agent, and the steps that are left
  do not run.
- **Limits.** The limits of the task's agent, such as its number of turns, hold for
  every step as well. Where a
  workspace limits how many tasks run at once, a step without room waits for
  another step of the task to end; when none is running, the task fails.
- **Changes.** A run keeps the steps as they were when it started.

A task has at most 20 steps, and a step has no steps of its own. On an update of
a saved task, `steps` replaces the whole list; `null` removes it.

## Troubleshooting

<AccordionGroup>
  <Accordion title="Deleting a saved task, or changing its agent, answers 409">
    Triggers still run it. A trigger was bound to one agent, so the saved task
    cannot move to another or disappear under it. Point those triggers at
    another saved task, or send `"task_definition_id": null` with
    `task_parameters.text`, then try again. A saved task that is a step of another one cannot be deleted
    either; the answer names the tasks to take it out of. The same goes for one an
    agent has as a tool: the answer names the agents.
  </Accordion>
</AccordionGroup>

## Related

<Columns cols={2}>
  <Card title="Schedule an agent" icon="clock" href="/guides/triggers/schedule-an-agent">
    A cron trigger, its limits, and how to check it fired.
  </Card>
  <Card title="Triggers and channels" icon="plug" href="/concepts/integration/triggers">
    What starts a task when nobody is there.
  </Card>
</Columns>
