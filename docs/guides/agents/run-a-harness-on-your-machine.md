---
title: Run a harness on your machine
type: guide
description: "Run agents' turns in Codex, Claude Code or an ACP agent signed in on your own machine: join the machine to the workspace and bind a harness client to it."
prerequisites:
  - /guides/agents/create-and-configure
related:
  - /guides/mcp/run-servers-on-your-machines
  - /guides/agents/deploy-from-a-folder
last_updated: 2026-12-21
---

Do this when agents should run on a coding CLI signed in on hardware you
control: your laptop, a build box, a machine next to a private repository. The
turns use the CLI's own subscription and run where its files are. AgentArea
keeps the task, its events, approvals, steering and stops, and drives the CLI
through the machine.

A workspace machine is one `agentarea dataplane` process with one key. It can
host the workspace's MCP servers, run harness turns, or both
([roles](#roles)). It dials **out** to the AgentArea API and holds one socket
open; AgentArea opens everything it needs through that socket, so no port is
opened on the machine.

## Prerequisites

- A deployment with data planes turned on (`AGENTAREA_MCP_TUNNEL_SECRET`), see
  [Run MCP servers on your own machines](/guides/mcp/run-servers-on-your-machines#prerequisites).
- Admin of the workspace: only admins join machines and see them.
- The `agentarea` binary of the same version as your AgentArea, for macOS or
  Linux, from the release assets (`agentarea-<version>-<os>-<arch>.tar.gz`).
- The CLI the machine runs, installed and signed in: `codex`, `claude`, or an
  ACP agent such as `gemini --acp`.

## Steps

<Steps titleSize="h3">
  <Step title="Create a harness client">
    In the workspace, create a client of kind **Codex**, **Claude Code** or
    **ACP** (Clients, New). Agents set to run on it ("Runs on" in an agent's
    settings) run their turns on the machine it is bound to.
  </Step>

  <Step title="Join the machine">
    Sign in through the browser; the machine joins the workspace you choose and
    keeps a key of its own in its state directory:

    ```bash
    agentarea dataplane --api https://api.example.com --login --workspace acme \
      --state-dir ~/.agentarea/machine \
      --role harness --harness codex --harness claude
    ```

    `--login` opens the sign-in page (and prints its URL for a machine without
    a browser), creates a join token that admits this one machine for ten
    minutes, joins with it and keeps nothing of your sign-in. `--workspace` is
    needed only when you are in more than one workspace. Later starts use the
    key and need neither.

    For a fleet, create a join token instead and give it in
    `AGENTAREA_DATAPLANE_JOIN_TOKEN` or a file named by `--join-file`, as in
    [Run the machine](/guides/mcp/run-servers-on-your-machines#steps).

    The machine logs `data plane connecting` and `Harnesses ready`, and
    reconnects with backoff when the socket drops.
  </Step>

  <Step title="Bind the client to the machine">
    Open the client's **Runner** tab and pick the machine under **Machine**.
    The list shows the machines that said they run this client's CLI. Or with
    the API:

    ```bash
    curl -s -X PUT "$AGENTAREA_URL/v1/workspaces/$WORKSPACE/clients/$CLIENT_ID/dataplane" \
      -H "Authorization: Bearer $AGENTAREA_TOKEN" -H "Content-Type: application/json" \
      -d '{"dataplane_id": "'"$DATAPLANE_ID"'"}'
    ```

    `{"dataplane_id": null}` unbinds it. Binding needs permission to edit the
    client; a machine that does not run harnesses, or one of another workspace,
    is refused with `422`. Within a few seconds the client shows **Online** and
    the models its CLI offers.
  </Step>

  <Step title="Run a task">
    Start a task on an agent that runs on the client. The turn streams into the
    task as it runs; steering, stopping and approvals work as for any agent.
  </Step>
</Steps>

## Roles

| Flag | Meaning |
|---|---|
| `--role mcp` | Host the workspace's MCP servers (the default when no role is given). Needs `AGENTAREA_MCP_BACKEND` |
| `--role harness` | Run the turns of harness clients bound to the machine. Needs at least one `--harness` |
| `--harness <kind>` | A CLI the machine runs: `codex`, `claude`, an ACP agent (`gemini`, `qwen`, ...) or `acp` with `--acp-command` |

Give both roles to one machine to host MCP servers and run turns at once:
`--role mcp --role harness --harness codex`.

Other harness flags:

| Flag | Default | Meaning |
|---|---|---|
| `--harness-dir` | `~/.agentarea/harness` | Where turns keep their task folders and profiles. Must not be inside `--state-dir` |
| `--login-from` | `~/.codex` for Codex | Where the CLI's sign-in lives; turns use it and cannot read it |
| `--capacity` | `2` | Turns one client runs at once |
| `--allow-domain` | none | A host every sandboxed turn may reach, besides the client's allowed domains; repeatable |
| `--acp-command` | none | The command of the `acp` harness |
| `--pass-env` | none | An env var an ACP harness keeps; repeatable |

## Sandbox

A client's turns run sandboxed unless its **Sandbox** setting is off: the CLI's
commands see only the task's folder and reach only the allowed hosts; anything
else waits for a person's approval. The machine's state directory, which holds
its key, is outside every turn's reach. Codex needs its managed network proxy
turned on once per machine, in `/etc/codex/requirements.toml`; the command asks
for your password through `sudo` unless it already runs as root:

```bash
agentarea dataplane --setup-codex
```

## Revoke

Revoke the machine with `DELETE .../dataplanes/$DATAPLANE_ID`. Its socket is closed, the clients bound to it are unbound, and
their turns in progress fail at once: the machine was revoked. They do not
move to another machine. Unbinding a client, or binding it to another
machine, fails its turns in progress the same way. Bind the clients to another
machine and start the runs again.

When the machine drops off without being revoked, a turn in progress waits
for it: once it reconnects, the turn resumes.
