---
title: Build an app
type: guide
description: "Have an agent, or Claude, build a small app with its own data and screen, and open it in AgentArea or in a chat."
prerequisites:
  - /concepts/integration/mcp
related:
  - /guides/mcp/build-a-live-page
  - /guides/mcp/connect-a-harness-to-agentarea
  - /reference/platform-toolsets
last_updated: 2026-12-28
---

Do this when people need to keep and change something together: contracts and
their dates, candidates, requests from a site. You describe the app, an agent
writes two files, and AgentArea runs the app: its database, access, history and
versions.

An app keeps its own data. To show numbers from a connection without keeping
them, [build a live page](/guides/mcp/build-a-live-page).

## Prerequisites

<Info>
- An agent with the `agentarea/apps` toolset. The workspace's AgentArea
  assistant has it. Give it to another agent in the agent's tools.
- Or an MCP client, such as Claude, connected to AgentArea. See
  [Connect a harness](/guides/mcp/connect-a-harness-to-agentarea).
</Info>

## Create the app

1. Open **Apps** and select **New app**. A new task opens with the request
   started.
2. Finish the sentence: what the app is for, what it keeps, what should be seen
   first. Send it.
3. Open the link the agent gives you. The app is also under **Apps**.

From Claude or another client, ask for the app in your own words. The client
reads `apps_guide` and publishes with `apps_publish`.

No model runs when somebody opens the app or works in it.

## Change it

Open the app and select **Change with an agent**, or ask your client to change
it. The agent reads the app's files, publishes a new version, and the data
stays.

Ask to go back to an earlier version at any time. Going back changes the app's
files, not its data. Only people who may edit the connection can read the files,
publish or go back.

## Share it

A new app is private to the person who asked for it, also when an agent built
it. To give it to a team, add its connection to a project: the project's members
can then open the app, and the project's agents can use its tools.

## Use its data from an agent

Each table of the app has the tools `list_<table>`, `add_<table>`,
`change_<table>` and `remove_<table>`. An agent uses them like any other tool,
under the workspace's policies, once it has access to the app's connection. The
agent that built the app can change its files but cannot read its data until you
give it that access. A person and an agent
see each other's changes, and the history says who made each one.

## Limits

- An app cannot call other connections. Let an agent read them and write to the
  app's tables.
- The screen has no network: styles, scripts and images are part of the app.
- A file kept in an app is at most 1.4 MB.
- An app stops when nobody uses it and starts again when somebody opens it.
