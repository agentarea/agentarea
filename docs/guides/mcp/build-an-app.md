---
title: Build an app
type: guide
description: "Have an agent, or Claude, build a small app over your connections or with data of its own, and pin it where you look."
prerequisites:
  - /concepts/integration/mcp
related:
  - /guides/mcp/build-a-live-page
  - /guides/mcp/connect-a-harness-to-agentarea
  - /reference/platform-toolsets
last_updated: 2026-12-29
---

You describe an app, an agent writes its files, and AgentArea keeps its access
and versions. An app is one of two kinds:

- **It shows what is in your connections**: how a product is doing, from
  analytics, a CRM and GitHub at once. Nothing is stored, and every opening
  reads the data afresh.
- **It keeps data of its own**, which people change together: contracts and
  their dates, candidates, requests from a site. AgentArea runs its database and
  history.

For one page nobody else needs to find, a file is enough:
[build a live page](/guides/mcp/build-a-live-page).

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
2. Finish the sentence: what the app is for, which connections it reads or what
   it keeps, what should be seen first. Send it.
3. Open the link the agent gives you. The app is also under **Apps**.

From Claude or another client, ask for the app in your own words. The client
reads `apps_guide` and publishes with `apps_publish`.

No model runs when somebody opens the app or works in it.

The link has the app's name in it: `/w/<workspace>/apps/shop-pulse/open`. It is
made from the app's name when the app is made and stays when the app is renamed.
A name with no Latin letters gives `app`: ask for the name you want in the link,
which `apps_publish` takes as `slug`. An app published before this opens by its
id, and an id always works.

## Allow an app to read connections

An app names the connections it reads and why. It can also read the workspace
itself: its tasks, schedules, streams and inbox. It reads as whoever opens it, only
with tools that change nothing, and shows only what that person's own access
reaches.

An app you published, or an agent built for you, opens at once. An app somebody
else published asks you the first time: select **Allow** if you agree. When they
publish a new version, it asks again.

## See where a number comes from

Beside an app are the connections it is made from: the logo, the `why` from
`app.yaml`, when it answered and how many rows. On a narrow screen they are in a
line at the bottom, and a tile has the logos beside its title. Select one to see
the records the app got from it. An app can also link a number or a row to the thing itself: a task, an event, another screen of the app, or a
page the data names, such as an issue on GitHub. Ask the agent for such links.
[How a page writes them](/guides/mcp/build-a-live-page#link-to-where-a-number-comes-from).

Answers are kept for five minutes in your tab, so moving between an app's
screens does not read them again.

## Pin it

Open the app, select the pin and choose where to keep it: in the sidebar, on the
workspace's dashboard, or in the overview of all your workspaces. Other screens
of an app can be pinned on their own.

## Arrange your dashboard

Apps you pin to the dashboard are tiles under its board: small, medium and
large. An app can give several, one for each question it answers.

1. Open **Dashboard** and select **Edit** beside **Apps**.
2. Under **Add a tile**, select the ones you want. Each preview shows your data.
3. Drag tiles to arrange them, or use a tile's menu. The minus takes a tile off.
4. Select **Done**.

The arrangement is yours alone. A workspace administrator can turn on **Show to
everyone** in a tile's menu. If no tile shows what you need, select **Build a new
one** and describe it, or **Change with an agent** in the menu of a tile.

Workspace administrators can pin an app for everyone. It appears only for the
members who have access to it, so share it as well.

## Change it

Open the app and select **Change with an agent**, or ask your client to change
it. The agent reads the app's files, publishes a new version, and the data
stays.

Ask to go back to an earlier version at any time. Going back changes the app's
files, not its data. Only people who may edit the connection can read the files,
publish or go back.

To keep an app's files in git, with the agents and connections of the same
business, [deploy it from a folder](/guides/agents/deploy-from-a-folder#apps).

## Share it

A new app is private to the person who asked for it, also when an agent built
it. To give it to a team, add its connection to a project: the project's members
can then open the app, and the project's agents can use its tools.

## Use its data from an agent

Each table of an app with its own data has the tools `list_<table>`, `add_<table>`,
`change_<table>` and `remove_<table>`. An agent uses them like any other tool,
under the workspace's policies, once it has access to the app's connection. The
agent that built the app can change its files but cannot read its data until you
give it that access. A person and an agent
see each other's changes, and the history says who made each one.

## Limits

- An app either reads connections or keeps data, not both. To keep what a
  connection says, let an agent read it and write to the app's tables.
- An app that reads connections changes nothing in them, and one answer it reads
  is at most 64 KB.
- An app that reads connections shows its data in AgentArea only, not in the chat
  of another client.
- The screen has no network: styles, scripts and images are part of the app.
- A file kept in an app is at most 1.4 MB.
- An app with its own data stops when nobody uses it and starts again when
  somebody opens it.
