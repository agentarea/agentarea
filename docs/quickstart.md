---
title: Quickstart
type: tutorial
description: "Install AgentArea on one machine with one command, then watch an agent stop and wait for your approval."
prerequisites: []
related:
  - /how-it-works
  - /guides/agents/create-and-configure
  - /guides/governance/require-human-approval
  - /self-host/docker-compose
  - /self-host/troubleshooting
last_updated: 2026-12-24
---

By the end you will have AgentArea running on your machine and an agent that
stops before a tool call until you approve it.

## Before you start

| You need | Check it with |
|---|---|
| Docker with Compose v2 | `docker compose version` prints `v2.x` or later |
| Free ports 3000, 4433, 7999, 8000 and 8025 | nothing else is listening on them |
| An API key for a model provider | OpenAI, Anthropic, OpenRouter or any OpenAI-compatible endpoint |

## Install and start

<Steps>
  <Step title="Run the installer">
    ```bash
    curl -fsSL https://raw.githubusercontent.com/agentarea/agentarea/main/scripts/install.sh | sh
    ```

    It downloads the Compose file into `./agentarea`, generates the credentials
    the stack needs, and asks whether to start it. Answer yes. The first start
    pulls the images, which takes a few minutes.
  </Step>

  <Step title="Check that it is up">
    ```bash
    curl http://localhost:8000/health
    ```

    The API answers with `"status":"healthy"`.
  </Step>

  <Step title="Sign up">
    Open `http://localhost:3000` and create an account. Use `localhost`, not
    `127.0.0.1`: sign-in is tied to this address.

    The screen asks for a code from an email. A fresh install sends mail to a
    catcher on your machine: open `http://localhost:8025` and copy the code from
    there.
  </Step>
</Steps>

## Watch an agent ask for approval

<Steps>
  <Step title="Add a model">
    Under **Models**, add your provider and its API key.
  </Step>

  <Step title="Create an agent with a tool">
    Create an agent, choose the model, and give it a tool.
  </Step>

  <Step title="Require approval">
    Under **Policies**, set that tool to *requires approval*.
  </Step>

  <Step title="Start a task">
    Give the agent a task that needs the tool. The run pauses at the call. Open
    **Inbox**, approve it, and the run carries on from where it stopped.
  </Step>
</Steps>

## Stop it

From the `agentarea` directory:

```bash
docker compose down
```

Your data stays in `./data`. `docker compose up -d` starts it again, and running
the installer again updates the Compose file and fills in new settings without
touching the ones you have.

<Warning>
This install is for one machine and people you trust: agents' code shares the
host's kernel. Before you let anyone else in, read
[Deploy with Docker Compose](/self-host/docker-compose).
</Warning>

## Related

<Columns cols={2}>
  <Card title="How it works" icon="sitemap" href="/how-it-works">
    One request, followed through every service.
  </Card>
  <Card title="Create and configure an agent" icon="robot" href="/guides/agents/create-and-configure">
    Models, tools, skills and context.
  </Card>
  <Card title="Require human approval" icon="user-check" href="/guides/governance/require-human-approval">
    Name the approvers and choose what waits for them.
  </Card>
  <Card title="Troubleshooting" icon="server" href="/self-host/troubleshooting">
    When a service will not come up.
  </Card>
</Columns>

To work on AgentArea itself, see [CONTRIBUTING.md](https://github.com/agentarea/agentarea/blob/main/CONTRIBUTING.md).
