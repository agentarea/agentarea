---
title: Let an agent call its connections from code
type: guide
description: "Give an agent the code toolset so it works with its MCP servers and APIs from TypeScript: many calls, loops and filters in one step, each still checked, approved and logged."
prerequisites:
  - /guides/agents/create-and-configure
related:
  - /reference/platform-toolsets
  - /concepts/governance/tool-authorization
  - /concepts/agents/context-strategies
last_updated: 2026-12-23
---

An agent normally calls one tool at a time, and every answer goes through the
model. For a job of many calls, such as reading every page of a list or
matching orders of two systems, that is slow and spends tokens on data the
model only passes on. With the `agentarea/code` toolset the agent writes one
script instead: the script makes the calls, filters and counts, and only what
it returns reaches the model.

<Info>
**Prerequisites**

- An agent with at least one connection, an MCP server or an API.
- The right to edit the agent.
</Info>

## Steps

<Steps titleSize="h3">
  <Step title="Add the toolset">
    In the agent's settings, turn on **Code** among the built-in tools. In a
    bundle folder, name it in the agent's file:

    ```yaml
    # agents/analyst.yaml
    name: analyst
    toolsets: [agentarea/code]
    connections: [crm, billing]
    ```

    The agent's connections now reach it through one tool, `code`, and are no
    longer listed as tools of their own. A tool that opens an app in the
    conversation stays separate.
  </Step>
  <Step title="Ask for a job">
    Give the task as usual; the agent decides to write a script. For "which
    customers with an open deal over 1000 have an unpaid invoice?" it writes
    something like this:

    ```typescript
    const deals = await tools.crm.list_deals({ status: "open" });
    const large = deals.filter((d) => d.amount > 1000);
    const invoices = await Promise.all(
      large.map((d) => tools.billing.list_invoices({ customer: d.customer_id, paid: false })),
    );
    return large.filter((_, i) => invoices[i].length > 0).map((d) => d.customer);
    ```
  </Step>
  <Step title="Read what it did">
    The task shows the script, and under it every call the script made with its
    arguments, answer, cost and, when it was refused, the reason.
  </Step>
</Steps>

## What governs a call made from code

The same rules as any tool call. The script runs apart from everything: it has
no network, no files and no credentials, and it cannot reach a connection
itself. When it calls a tool it stops, the run makes the call, and the script
goes on with the answer.

- **Policy.** A tool the policy denies is not offered to the script, and a
  denied call throws an error the script can handle.
- **Approval.** A call that needs a person waits for one, for hours if it has
  to. The calls made before it are not made again.
- **Limits.** Every call counts toward the run's tool-call limit, its budget and
  the spend caps. One script may make 200 calls.
- **Log.** Every call is an event of the task, tied to the script by
  `parent_tool_call_id`.

Rules name the connection's tools as before (`conn:<connection id>:<tool>`). A
rule for `agentarea/code` decides whether the agent may write scripts at all.

## Limits

| What | Limit |
|---|---|
| Tool calls of one script | 200 |
| Code | 64 KB |
| Calls at once | 10, or the policy's `max_tool_calls_per_turn` when it is lower |
| Arguments of one call; of all calls together | 256 KB; 4 MB |
| Computing between two calls | 10 seconds, 128 MB of memory |
| One answer; all answers of a script | 8 MB; 16 MB |

A returned value over 8000 characters is saved whole as a file of the task,
where the [shell](/concepts/sandbox/sessions) can work on it; the agent reads
its path and a preview.

## Troubleshooting

| What you see | Why | What to do |
|---|---|---|
| The agent has no `code` tool | It has no connection a script could call | Attach a connection |
| `there is no tools.<name>` | The script used a name that is not a connection's | The error lists the names; the agent corrects itself |
| `the code computed for more than 10s` | The script loops without calling a tool | Ask for a smaller job, or give the agent the shell for heavy computing |
| `The script was stopped: it asked for more than the 200 tool calls` | The job needs more calls than one script may make | Ask for it in parts |
