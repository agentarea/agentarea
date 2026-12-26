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
    On a Linux machine with Docker, open **Infrastructure → Machines** in the
    web app, choose **Add machine** and run the command it shows. It fetches the
    `agentarea` binary from the platform image and joins with a token that
    admits one machine and expires in a day. For Claude Code it also signs you
    in (see [Sign in to Claude Code](#sign-in-to-claude-code)). The page shows
    when the machine has connected.

    Or start the binary yourself.
    Sign in through the browser; the machine joins the workspace you choose and
    keeps a key of its own in its state directory:

    ```bash
    agentarea dataplane --api https://api.example.com --login --workspace acme \
      --state-dir ~/.agentarea/machine \
      --role harness --harness codex
    ```

    For Claude Code add `--harness claude --allow-unsandboxed`, after reading
    [Sandbox](#sandbox).

    `--login` opens the sign-in page (and prints its URL for a machine without
    a browser), creates a join token that admits this one machine for ten
    minutes, joins with it and keeps nothing of your sign-in. `--workspace` is
    needed only when you are in more than one workspace. Later starts use the
    key and need neither.

    On a machine without a browser, the sign-in still returns to the machine
    itself, on `http://127.0.0.1:<port>/callback`, the first free of ports
    51789, 51790 and 51791. Forward that port from your computer before you
    open the printed URL there; the port is the one in the URL's
    `redirect_uri`:

    ```bash
    ssh -L 51789:127.0.0.1:51789 you@the-machine
    ```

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
    client and to manage the machine; a machine you may not manage, one that
    does not run harnesses or this client's CLI, or one of another workspace,
    is refused with `422`. Every turn asks again whether whoever bound the
    client may still manage the machine; when they no longer may, the machine
    stops running the client's turns until someone who may binds it again. Within a few seconds the client shows **Online** and
    the models its CLI offers.
  </Step>

  <Step title="Run a task">
    Start a task on an agent that runs on the client. The turn streams into the
    task as it runs; steering, stopping and approvals work as for any agent.
  </Step>
</Steps>

## See what is left of the subscription

A harness spends the usage windows of the subscription its CLI is signed in
with, not money. The client's page shows under **Subscription** what is left of
the five hours and of the week, and when each resets. The API gives the same in
`plan_usage` of the client.

- Codex and Claude Code report it; an ACP agent, or a CLI signed in with an API
  key, does not, and nothing is shown.
- It is the whole account's use, your own work in the CLI included, as the CLI
  said when a task last ended on the machine.
- When people have their own sign-ins on one machine, it is the account of
  whoever's task ended last.
- The machine must run a version of `agentarea` that reports it. After an update of
  the platform, update the machine too.

## Sign in to Claude Code

Claude Code's turns do not use the sign-in of the machine's user. Each person
whose tasks run on the machine has one of their own, in
`<harness-dir>/profiles/<user id>/claude`. The command from **Add machine**
signs in whoever added it. For another person, on the machine:

```bash
profile="$HOME/.agentarea/harness/profiles/$USER_ID/claude"
mkdir -p "$profile"
HOME="$profile" CLAUDE_CONFIG_DIR="$profile" claude auth login
```

Codex uses the sign-in in `--login-from` for everyone, and an ACP agent its own.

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
| `--allow-unsandboxed` | off | Run turns without a command sandbox: Claude Code, ACP agents, and Codex clients whose sandbox is off; see [Sandbox](#sandbox) |
| `--acp-command` | none | The command of the `acp` harness |
| `--pass-env` | none | An env var an ACP harness keeps; repeatable |

## Sandbox

Only Codex has a command sandbox. Its commands see only the task's folder and
reach only the allowed hosts, unless the client's **Sandbox** setting is off;
anything else waits for approval. The machine's state directory, which holds
its key, is outside the reach of sandboxed turns only.

Claude Code and ACP agents have no command sandbox: what they run may do
whatever the machine's user may, including reading the machine's key and the
CLI logins. The same is true of a Codex client whose sandbox is off.

A machine runs turns without a sandbox only when started with
`--allow-unsandboxed` (or `AGENTAREA_DATAPLANE_ALLOW_UNSANDBOXED=true`).
Without it the machine does not start with `--harness claude` or an ACP
harness, and it fails the turns of a client whose sandbox is off and says so.
Allow it only on a machine that holds nothing you need to keep from the people
who can use its clients: a container or a separate user is safest.

### Who can do what

- Anyone who can use a client can run an agent on it, so on its machine too.
- Only someone who may manage the machine can approve what a CLI asks for
  there. Whoever started the task can refuse it, not approve it.
- While a client is bound, only someone who may manage the machine can turn its
  sandbox off, allow more hosts or change its kind.

Codex needs its managed network proxy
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
