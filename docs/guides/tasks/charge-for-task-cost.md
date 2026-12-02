---
title: Charge your users for task cost
type: guide
description: "Read what each task and each turn cost in model spend and tokens, attributed to your own end user, from the task, its terminal events, or a signed webhook."
prerequisites:
  - /guides/tasks/start-a-task
related:
  - /guides/tasks/stream-events
  - /reference/mcp-tool-call-context
  - /guides/governance/set-a-budget
last_updated: 2026-11-30
---

Do this when your app runs AgentArea tasks on behalf of its own users and bills
them for it. AgentArea reports what a task cost; deciding the price is yours.

## Prerequisites

<Info>
- An API key or service client. Only those callers may set `end_user_id`,
  `metadata` and `webhook` on a task, and only they read `end_user_id` and
  `metadata` back. A browser session gets 403 setting them and `null` reading
  them.
- For the webhook: an HTTPS endpoint the deployment's outbound policy lets the
  worker reach, and a secret of 32 to 512 characters.
</Info>

## The numbers

| Field | Where | Meaning |
|---|---|---|
| `total_cost` | Task read (`GET …/tasks/{task_id}`, lists), `task.completed`/`task.failed`/`task.cancelled` `data`, webhook body | Model spend of the task so far in USD, including delegated child tasks. A decimal string on events and webhooks, a number on the task read |
| `total_tokens` (task read) / `tokens_used` (events, webhook) | Same | Model tokens of the task so far |
| `end_user_id`, `metadata` | Task read (API callers only), webhook body | What you set when you created the task |

A task that takes follow-ups ends every turn with `task.completed`
(`data.execution_status: "waiting"`), and each turn's `total_cost` and
`tokens_used` are the **running totals of the task**. Charge the difference
from the last value you processed for that task.

`execution_status` says what the run does after the event: `waiting` (it takes
a follow-up), `completed` (it ended), or `settling` on `task.cancelled` (it is
still recording the call the cancel interrupted; a later delivery does not
follow, and `total_cost` can still grow by that call's cost on the task read).

## Steps

<Steps titleSize="h3">
  <Step title="Tag the task with your end user and ask for a webhook">
    ```bash
    curl -s -X POST "$AGENTAREA_URL/v1/workspaces/$WORKSPACE/agents/$AGENT_ID/tasks/sync" \
      -H "Authorization: Bearer $AGENTAREA_API_KEY" \
      -H "Content-Type: application/json" \
      -d '{
        "description": "Summarize the attached report",
        "end_user_id": "user-42",
        "metadata": {"chatId": "c-9"},
        "webhook": {"url": "https://app.example.com/agentarea/webhook", "secret": "'"$WEBHOOK_SECRET"'"}
      }'
    ```

    `webhook.secret` is write-only: it goes to the secret manager and is never
    returned. Without it deliveries are unsigned.
  </Step>

  <Step title="Receive the webhook">
    AgentArea POSTs one JSON body per terminal event, `task.completed`,
    `task.failed` or `task.cancelled` (other events:
    [Bill a delegation when it happens](#bill-a-delegation-when-it-happens)):

    ```http
    POST /agentarea/webhook HTTP/1.1
    Content-Type: application/json
    X-AgentArea-Event: task.completed
    X-AgentArea-Delivery: 9e8d…
    X-AgentArea-Signature: t=1760263200,v1=5f0c…

    {"version":"1","type":"task.completed","event_id":"9e8d…","task_id":"3f2a…",
     "agent_id":"9b1d…","execution_id":"task-3f2a…","status":"completed",
     "execution_status":"waiting","end_user_id":"user-42","metadata":{"chatId":"c-9"},
     "total_cost":"0.0123","tokens_used":4200,"result":"…","error":null,
     "failure_reason":null,"timestamp":"2026-10-12T10:00:00+00:00"}
    ```

    Verify before trusting it: recompute HMAC-SHA256 with your secret over
    `<t>.<raw body>`, compare with `v1` in constant time, and reject a `t` more
    than five minutes old. Deduplicate on `X-AgentArea-Delivery` (the event id):
    a delivery that got a 5xx, a 429 or no answer is retried, a 4xx is not.
  </Step>

  <Step title="Or read the task">
    ```bash
    curl -s "$AGENTAREA_URL/v1/workspaces/$WORKSPACE/agents/$AGENT_ID/tasks/$TASK_ID" \
      -H "Authorization: Bearer $AGENTAREA_API_KEY" \
      | jq '{status, total_cost, total_tokens, end_user_id, metadata}'
    ```

    `total_cost` and `total_tokens` are written when a turn ends, so a running
    task reads the totals of its last finished turn.
  </Step>
</Steps>

## Bill a delegation when it happens

Do this when a charge depends on something inside the turn, such as the agent
delegating to another agent, and must not wait for the turn to end or depend on
your app reading the task's event stream at that moment.

Name the event types in `webhook.events`:

```json
"webhook": {
  "url": "https://app.example.com/agentarea/webhook",
  "secret": "…",
  "events": ["delegation.completed", "task.completed", "task.failed", "task.cancelled"]
}
```

The list replaces the default, so keep the three terminal types in it if you
still want them. The types a webhook can take:

| Types | Sent when |
|---|---|
| `task.started`, `task.completed`, `task.failed`, `task.cancelled` | The task's run starts, and each time a turn ends |
| `delegation.started`, `delegation.completed`, `delegation.failed` | The agent hands work to another agent, and how that ended |
| `approval.requested`, `approval.decided`, `input.request`, `input.response` | The task waits for a person, and the answer |
| `budget.warning`, `budget.exceeded` | The task nears or hits its budget |

Any other type, a live-only one like `llm.call.chunk`, an empty list or a type
listed twice is refused with 422 at `webhook.events`.

A terminal event keeps the body shown above. Every other type arrives in one
envelope, with under `data` the event's stored data, the fields the task's
event feed carries for it:

```json
{"version":"1","type":"delegation.completed","event_id":"4c1e…","task_id":"3f2a…",
 "agent_id":"9b1d…","execution_id":"task-3f2a…","end_user_id":"user-42",
 "metadata":{"chatId":"c-9"},"seq":17,"timestamp":"2026-11-30T10:00:00+00:00",
 "data":{"tool_name":"…","tool_call_id":"…","target_agent_id":"7a0c…",
  "target_agent_name":"Estimator","child_task_id":"b81f…","success":true,
  "child_cost":0.0412,"child_iterations":3,"reserved_budget":"0.50","iteration":2,
  "task_id":"3f2a…","agent_id":"9b1d…","execution_id":"task-3f2a…","workspace_id":"…"}}
```

Headers and signature are the same as for a terminal event; the signature
covers this body.

What to rely on:

- **Charge what a delegation cost on `delegation.completed`**, where
  `data.success` and `data.child_cost` (USD the child task spent) are final.
- **Charge a delegation as a unit on `delegation.started`** when the person
  pays for the work being started, whatever its outcome. It is sent before the
  child task exists and can be followed by `delegation.failed` instead.
- **A continued subtask is not a new one.** A delegating agent may go on with a
  subtask it started earlier (its answer to the subtask's question, a
  correction): that `delegation.started` has `data.continued: true` and the
  subtask's `data.child_task_id`. Do not charge it as another unit.
- **At least once.** `event_id` (also `X-AgentArea-Delivery`) is the same on
  every retry and replay of an event: make the charge idempotent on it.
- **No order.** An event whose delivery failed is retried while later ones go
  out. `seq` is the event's position in the task's feed; sort by it when order
  matters.
- **Retries.** A 5xx, a 429 or no answer is retried, up to 20 attempts over
  several hours; then the delivery is set aside until an operator replays it. A
  4xx is set aside at once.
- **Events are sent on the task they happen in.** Delegation events belong to
  the delegating task, so its webhook receives them. A delegated child task
  does not inherit the webhook: nothing is posted for the child's own events.
- `total_cost` on the delegating task's terminal event already includes its
  children. Do not add `child_cost` to it.

## Verify

Start a task with a webhook pointing at a request bin, wait for the turn to
end, and check one delivery arrived with `X-AgentArea-Event: task.completed`
and a `total_cost` equal to `GET …/tasks/{task_id}`'s.

## Troubleshooting

<AccordionGroup>
  <Accordion title="The task is created with 422 webhook.url">
    The URL is not http(s), or it resolves to an address the deployment's
    outbound policy refuses (private and metadata addresses, unless the
    operator allows them).
  </Accordion>
  <Accordion title="No delivery arrives">
    Deliveries go through the worker's channel delivery stream, so the worker's
    channel delivery consumer must be running. A 4xx from your endpoint is not
    retried.
  </Accordion>
  <Accordion title="Two deliveries for one turn">
    At-least-once: deduplicate on `X-AgentArea-Delivery`.
  </Accordion>
</AccordionGroup>

## Related

<Columns cols={2}>
  <Card title="Stream task events" icon="list-check" href="/guides/tasks/stream-events">
    Read the same terminal events live
  </Card>
  <Card title="MCP tool call context" icon="book" href="/reference/mcp-tool-call-context">
    How end_user_id and metadata reach your tool servers
  </Card>
</Columns>
