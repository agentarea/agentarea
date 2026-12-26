---
title: Run MCP servers on your own machines
type: guide
description: "Join your own Docker host to a workspace and run chosen MCP servers there: the machine dials out to AgentArea, nothing is opened in your network."
prerequisites:
  - /guides/mcp/add-a-hosted-server
related:
  - /guides/mcp/add-a-hosted-server
  - /guides/mcp/connect-a-private-server
  - /guides/agents/run-a-harness-on-your-machine
last_updated: 2026-12-23
---

Do this when an MCP server should run on hardware you control: next to data
that must not leave your network, on a host with a GPU, behind your own proxy,
or under your own resource limits. Each machine runs one `agentarea dataplane`
process. It dials **out** to the AgentArea API over a WebSocket and holds it
open; AgentArea starts, calls and stops MCP servers through that socket. No
port is opened on the machine.

A machine has roles: it hosts MCP servers (`--role mcp`, the default), runs the
turns of harness clients bound to it (`--role harness`, see [Run a harness on
your machine](/guides/agents/run-a-harness-on-your-machine)), or both, with one
key and one socket. Only machines with the `mcp` role take MCP servers.

Where a server runs is a setting of its connection (`run_on`), one of three:

| `run_on` | Where the server runs |
|---|---|
| `platform` (the default) | On AgentArea, even when the workspace has machines |
| `machine` | On the one machine the connection names (`dataplane_id`) and nowhere else |
| `machines` | On whichever of the workspace's connected machines has the most free memory that covers the server's memory limit, picked each time the server starts |

Only a docker or command connection runs on a machine. When its machine is not
connected, revoked or not the workspace's, or, with `machines`, no connected
machine has the memory for it, a call fails with an error that says so:
AgentArea never falls back to running the server itself. Compute on your
machines is not metered or billed.

## Prerequisites

- A deployment with data planes turned on: `AGENTAREA_MCP_TUNNEL_SECRET` set
  ([Configuration](/self-host/configuration), Workspace machines).
  Without it, creating a join token answers `409` "data planes are not enabled
  on this deployment".
- Admin of the workspace: only admins create join tokens, see machines and
  name a machine on a connection.
- A Linux host with Docker, which can open outbound HTTPS to your AgentArea API.
- gVisor (`runsc`) registered as a Docker runtime, or `AGENTAREA_MCP_ISOLATION=standard`
  on the machine. See [Isolation](#isolation).
- The `agentarea/agentarea-platform` image of the same version as your
  AgentArea.

## Steps

In the web app, **Infrastructure → Machines → Add machine** gives a command
that does the first two steps for one machine, and the page shows when it has
connected. The same page lists the machines and revokes them. By hand:

<Steps titleSize="h3">
  <Step title="Create a join token">
    A join token admits machines until it expires, you revoke it, or it has
    admitted `max_uses` of them (no limit when unset). It is shown once.

    ```bash
    curl -s -X POST "$AGENTAREA_URL/v1/workspaces/$WORKSPACE/dataplanes/join-tokens" \
      -H "Authorization: Bearer $AGENTAREA_TOKEN" -H "Content-Type: application/json" \
      -d '{"name": "office", "max_uses": 3, "expires_at": "2027-01-31T00:00:00Z"}'
    ```

    Or with the CLI: `agentarea dataplane-tokens create --data '{"name": "office"}'`.
    Keep the `token` from the answer (`aadpj_...`). On a machine where you can
    sign in through a browser, skip this step: `agentarea dataplane --login`
    creates a token for that one machine and joins with it. A workspace holds at most 50
    machines that are not revoked (`AGENTAREA_DATAPLANE_MAX_MACHINES` on a
    self-hosted AgentArea); a join past that is refused with `409`. See
    [Limits](#limits) for when a machine stops counting.
  </Step>

  <Step title="Run the machine">
    The machine starts MCP servers as sibling containers on a Docker network,
    and must sit on that network to reach them. On the first start it trades the
    join token for a key of its own and writes it to its state directory; later
    starts use the key, so keep the state volume: a machine without it joins
    again on every start, as a new machine, and uses one more of the token's
    `max_uses` and of the workspace's places each time. The machine reads the join
    token from `AGENTAREA_DATAPLANE_JOIN_TOKEN` or from a file named by
    `--join-file`, never from its command line, where `ps` and `docker inspect`
    would show it. `--api` must be `https`, except for `localhost`; on a network
    you trust, `--insecure` allows `http`.

    ```yaml
    # compose.yaml on the machine
    services:
      dataplane:
        image: agentarea/agentarea-platform:<version>
        command:
          - dataplane
          - --api=https://api.example.com
          - --name=office-1
        user: "0"   # drives the Docker socket
        restart: unless-stopped
        environment:
          AGENTAREA_DATAPLANE_JOIN_TOKEN: ${AGENTAREA_DATAPLANE_JOIN_TOKEN}
          AGENTAREA_MCP_BACKEND: docker
          AGENTAREA_MCP_NETWORK: agentarea-mcp
        volumes:
          - /var/run/docker.sock:/var/run/docker.sock
          - dataplane-state:/var/lib/agentarea/dataplane
        networks: [agentarea-mcp]
    networks:
      agentarea-mcp:
        name: agentarea-mcp
    volumes:
      dataplane-state:
    ```

    The same with `docker run`:

    ```bash
    docker network create agentarea-mcp
    docker run -d --name agentarea-dataplane --restart unless-stopped --user 0 \
      --network agentarea-mcp \
      -e AGENTAREA_DATAPLANE_JOIN_TOKEN \
      -e AGENTAREA_MCP_BACKEND=docker -e AGENTAREA_MCP_NETWORK=agentarea-mcp \
      -v /var/run/docker.sock:/var/run/docker.sock \
      -v agentarea-dataplane:/var/lib/agentarea/dataplane \
      agentarea/agentarea-platform:<version> \
      dataplane --api https://api.example.com --name office-1
    ```

    The `AGENTAREA_MCP_*` limits of the Docker backend (`AGENTAREA_MCP_MAX_CONTAINERS`,
    `AGENTAREA_MCP_MEMORY`, `AGENTAREA_MCP_CPU` and their maximums) apply on the
    machine as they do on the platform. A server gets 512 MB and one CPU unless
    its spec asks for more (`json_spec.resources.limits`), and it may ask for at
    most `AGENTAREA_MCP_MAX_MEMORY` and `AGENTAREA_MCP_MAX_CPU`, which default to
    the same 512 MB and one CPU. A browser needs about 2 GB: run the machine with,
    for example, `-e AGENTAREA_MCP_MAX_MEMORY=4g -e AGENTAREA_MCP_MAX_CPU=2.0`. The machine logs `data plane connecting`
    and reconnects with backoff when the socket drops.

    The machine reports its memory (total and available, from the host's
    `/proc/meminfo`), its CPUs and the default limit `AGENTAREA_MCP_MEMORY` when
    it connects, and again about every 10 seconds while it is connected. With
    `AGENTAREA_MCP_BACKEND=kubernetes` that is the memory of the node the
    `agentarea dataplane` process runs on, not of the cluster. A machine that
    cannot read `/proc/meminfo`, such as a macOS host, still runs the servers
    that name it, but `run_on: machines` never picks it; neither does it pick
    a machine that has not reported for 30 seconds.
  </Step>

  <Step title="Check that it is connected">
    ```bash
    curl -s "$AGENTAREA_URL/v1/workspaces/$WORKSPACE/dataplanes" \
      -H "Authorization: Bearer $AGENTAREA_TOKEN"
    ```

    The machine is listed with `"connected": true`, its `id`, its `name`, its
    version, and its `roles` and `harnesses`. Keep the `id`: a connection names
    the machine by it.
  </Step>

  <Step title="Run a connection on your machines">
    On the connection's page, set **Run on** to a machine, or to **Any of my
    machines**. Through the API, send the machine's id as the connection's
    `dataplane_id`, or `run_on: machines`:

    ```bash
    curl -s -X PATCH "$AGENTAREA_URL/v1/workspaces/$WORKSPACE/connections/$CONNECTION_ID" \
      -H "Authorization: Bearer $AGENTAREA_TOKEN" -H "Content-Type: application/json" \
      -d '{"mcp": {"dataplane_id": "'"$DATAPLANE_ID"'"}}'

    curl -s -X PATCH "$AGENTAREA_URL/v1/workspaces/$WORKSPACE/connections/$CONNECTION_ID" \
      -H "Authorization: Bearer $AGENTAREA_TOKEN" -H "Content-Type: application/json" \
      -d '{"mcp": {"run_on": "machines"}}'
    ```

    A `dataplane_id` alone means `run_on: machine`. A new connection takes the
    same fields: under `mcp` on `POST .../connections/`, or under `instance`
    on `POST .../connections/mcp/with-spec`. A URL server is refused with
    `422`, and so is a `dataplane_id` with `run_on` other than `machine`. You
    need edit on the connection, and the right to manage the workspace's
    machines (a workspace admin): a machine that is not one of the
    workspace's, or that you may not manage, is refused with `422` "Machine
    ... was not found in this workspace", and `run_on: machines` without that
    right with `403`. Moving a connection off a machine, to AgentArea or
    elsewhere, takes the same right over that machine, and moving it off
    `run_on: machines` the right to manage the workspace's machines; without
    it the change is refused with `403`. A machine that is revoked holds
    nothing back.

    Changing what a connection runs on a machine takes the right to put it
    there too: its server's image, command or URL, and the connection's own
    settings such as `environment`. Without it the change is refused with
    `403`. Move a connection off a revoked machine before you change it.

    With `run_on: machines`, each start goes to the connected machine with the
    most free memory among those whose free memory covers the server's memory
    limit (`json_spec.resources.limits.memory`, or the machine's default). The
    server stays on that machine until it stops; its next start may go to
    another. A machine's free memory is the smaller of what it last reported
    available and its total less the limits of the servers AgentArea has
    already placed there, so servers starting together never take more than
    the machine has.

    A change of where the connection runs stops the server if it is running;
    its next call starts it in the new place. A server still answering a call
    when the change lands moves once its calls end. `{"mcp": {"run_on":
    "platform"}}` (or `"dataplane_id": null`) moves it back to AgentArea. When
    the machine it ran on is offline at that moment, the server and its
    environment stay on that machine until it connects again, which then
    removes them, or until you revoke it. In a
    [bundle](/guides/agents/deploy-from-a-folder), an MCP connection names its
    machine by name, `machine: office-1`, or says `run_on: machines` or
    `run_on: platform`.
  </Step>
</Steps>

## Keep a server's files between runs

A server is stopped when it is idle, and its next start gets a fresh
container. On the enterprise edition a server on your machine can keep one
directory, for example a browser's cookies and logins. Its spec names it:

```json
{"type": "docker", "port": 8080, "state": {"path": "/state"}}
```

AgentArea puts the files there before each start and takes them back when the
server stops, encrypted in the deployment's object storage. The image must
create the directory, owned by the user it runs as.

The files may hold logins, so they stay where they were made:

- **One machine, one program.** A server starts only with files that came from
  the same machine, the same image, command, state directory and environment
  variables. On another machine, one attached later included, or with another
  image it starts without them, and you sign in there anew. With
  `run_on: machines` each machine keeps its own. A new version of the same
  image, or a new value of the same secret, keeps the files.
  Variables that decide what code runs, such as `NODE_OPTIONS` or `LD_PRELOAD`,
  must be plain values here: a server that keeps files is refused with one as a
  secret.
- **No download.** The API, the web app and the CLI take files and give none
  back.
- **30 days.** Files no server has started with for 30 days are deleted, and so
  are those of a deleted connection.

While a server runs, the machine holds its files in the container, and whoever
controls that machine can read them. They go with the container when it stops.

On the connection's page, under **Files**, upload files or delete them all. An
uploaded file is added to the others and replaces one of the same name; a
running server stops first and its own files are kept. The upload is for the
server as it is set up now; with `run_on: machines` and no files yet,
the first machine to start the server gets it. The section is shown only to
those who manage the connection: its creator, a manager of its folder or a
workspace admin. Edit is not enough.

With the CLI, prepare a folder and upload it whole:

```bash
agentarea mcp files push stealth-browser ./my-files
```

`push` replaces every file, on every machine, and stops a running server first;
it is refused with `409` while the server answers a call. It needs the right to
manage the connection, and on a personal connection only its owner can push.
The files hold at most 40 MB; symbolic links are left out. When a run leaves
more, the files of the run before it stay. When a machine goes offline, its
servers' files are taken back once it returns, unless the server has started
again elsewhere or its files were pushed meanwhile.

A server that declares `state` runs only on a machine, whose agent must be of
a version that keeps files; on AgentArea its start is refused. The open-source
edition ignores `state` and keeps nothing.

## Run a copy for each task

By default every task that uses a connection talks to the same running server.
For a server with state in its process, such as a browser with its tabs, turn
on **A copy for each task** on the connection's page, or set
`"per_task": true` in its spec. Each task then gets a server of its own, with
the connection's settings and secrets. The copy stops when the task ends, when
an answered task has waited two minutes for your next message, or when it is
idle for the platform's idle timeout. A later message in the task starts a new
copy. A call made outside a task uses the connection's own server.

A copy starts with the files the connection keeps, and its changes to them are
not kept on their own: copies that run at once would overwrite each other's. To
keep those of one task, call `POST /connections/{id}/files/from-task/{task_id}`
while its server runs, or use **Keep login** beside a browser. Replacing or
deleting the files stops the copies, so a task's next call starts one with the
new files. It is refused with `409` while a copy serves a call.

Each copy takes the server's whole memory limit. When the machine, or every
machine with `run_on: machines`, has no room, or the machine already runs
`AGENTAREA_MCP_MAX_CONTAINERS` servers, the task waits and tries again
about every 30 seconds (every 2 minutes after the first 20), for up to 24
hours, without calling the model. There is no order among waiting tasks. For
example, a machine with 8 GB free runs four 2 GB browsers at once; of ten
tasks, six wait until others end.

A server whose limit is more than any of the machines has in total fails at
once: waiting would not help. A connection that names one machine is checked
the same way, with or without copies, when that machine reports its memory.

Tasks of an agent that runs on a client (Codex or Claude Code) still share the
connection's own server.

## Isolation

By default the machine runs every MCP server under gVisor
(`AGENTAREA_MCP_ISOLATION=untrusted`): the server's system calls go to gVisor's
user-space kernel, not to the host's. That needs gVisor installed and its
`runsc` runtime registered with Docker (`docker info` lists it under
Runtimes). A machine without it refuses to start and says so:

```
container runtime "runsc" is not installed on this host (available: io.containerd.runc.v2, runc);
refusing to start without the requested isolation. AGENTAREA_MCP_ISOLATION is "untrusted", which runs
every MCP server under gVisor: install gVisor and register its runsc runtime with Docker, or set
AGENTAREA_MCP_ISOLATION=standard ...
```

On a host where you do not want gVisor, set `AGENTAREA_MCP_ISOLATION=standard`
in the machine's environment. Servers then run under Docker's default runtime
(runc) with every Linux capability dropped, no new privileges and a process
limit, but they share the host's kernel: a kernel exploit in a server reaches
the host. Choose it for servers whose code you trust, or on a host that runs
nothing else.

## Pull private images

When a server's image is in a private registry, register a credential for that
registry once. The password stays in a workspace secret; the credential names
the secret, so create the secret first (Settings, Secrets) and use its id:

```bash
curl -s -X POST "$AGENTAREA_URL/v1/workspaces/$WORKSPACE/dataplanes/registry-credentials" \
  -H "Authorization: Bearer $AGENTAREA_TOKEN" -H "Content-Type: application/json" \
  -d '{"registry": "ghcr.io", "username": "deploy-bot", "secret_id": "'"$SECRET_ID"'"}'
```

Or with the CLI: `agentarea dataplane-registries create`, `list` and `delete`.
`registry` is the host as it appears in image names: `ghcr.io`,
`registry.example.com:5000`, or `docker.io` for images with no host. Only
workspace admins manage credentials, and the secret cannot be deleted while a
credential uses it.

Each time a server starts on one of your machines, AgentArea reads the secret
and sends it with that start only. The machine pulls with it and keeps it
nowhere: Docker gets it on the pull request (no `docker login`, nothing in
`~/.docker/config.json`); on Kubernetes it is an image pull secret of that
server alone, deleted with it. An image whose host has no credential is pulled
anonymously. When the registry refuses the pull, the server fails with an error
naming the registry, for example `registry ghcr.io refused the workspace's
credential for image ghcr.io/acme/server:1`.

Credentials are used only on your machines. Servers that run on the platform
pull as the platform does and are never given them.

## Revoke

Revoke a machine and the control plane closes its socket as revoked; its key is
refused as revoked from then on, and the harness clients bound to it are
unbound. The machine then removes every MCP server it
started (the containers labelled `agentarea.io/dataplane-id=<its id>`), logs
each one it removed and exits with an error instead of reconnecting. A machine
that was offline when it was revoked does the same the next time it connects.
With a restart policy such as `unless-stopped` the container keeps restarting
and being refused, so remove it once the machine is revoked.

Only that explicit revoke removes the servers. Any other refusal, such as a
`401` from a proxy in front of AgentArea, is logged as an error; the machine
keeps its servers and tries again every few minutes.

```bash
curl -s -X DELETE "$AGENTAREA_URL/v1/workspaces/$WORKSPACE/dataplanes/$DATAPLANE_ID" \
  -H "Authorization: Bearer $AGENTAREA_TOKEN"
```

Revoke the join token (`DELETE .../dataplanes/join-tokens/$TOKEN_ID`) to admit
no new machines; machines that already joined keep their keys.

When a machine disconnects and does not connect again within 30 seconds, the
servers it ran are released. A server whose connection names the machine fails
each call with `the machine this MCP server runs on is not connected` until it
is back; it never starts on AgentArea or on another machine. A server with
`run_on: machines` starts on another connected machine with the memory for it,
never on AgentArea. A machine back within those 30 seconds keeps its servers.
When it connects again later, it removes the servers it still runs that were
stopped meanwhile. A connection whose machine is revoked fails each call until
it names another machine, or none to run on AgentArea.

## Watch and drive the agent's browser

When an agent uses the `agentarea-stealth-browser` image (0.4.0 or later), its
task has a **Browser** button. It opens the agent's page in the panel beside the
conversation: watch it, or click, type and open addresses in it yourself, for
example to sign in or solve a captcha. Pause the task first if you do not want
the agent to go on meanwhile.

- The panel holds a tab for each browser the task can use, named by its
  connection, and for each file you open from the conversation. The button shows
  the browser that runs first.
- A web link in the conversation opens in that browser, in a page of its own.
  Hold Cmd or Ctrl to open it in your own browser.
- Whoever started the task and workspace admins can open it, if they may use
  the connection.
- Looking at a browser starts none. Opening a link or an address does, and it
  takes the server's whole memory limit on the machine until it is idle.
- With `per_task`, a sign-in lasts for that task only. **Keep login** makes the
  files of this task's browser those every later task on that machine starts
  with; tasks that
  run go on as they are. It needs edit on the connection, a server that declares
  `state`, and a machine whose agent is of this version or later.
- When a page asks to sign in, because there is no saved login or it has
  expired, the browser (0.5.0 or later) tells the agent to ask you: open the
  browser from the task, sign in, press **Keep login** and answer. The agent then
  goes on. An agent that cannot ask reports that the sign-in is needed.
- The agent opens web pages only. It cannot read the container's files, the
  saved logins among them, or write its session to a file (0.5.0 or later).
- The agent is not offered the tool behind it, `browser_view`. A tool policy on
  that name can turn the pane off.

## Limits

- The first start of an image on a machine waits for its download. A start
  that runs out of time leaves the download running; the next start uses the
  image once it is there.
- Servers given as an image run as they are. Servers given as an `npx` or
  `uvx` command that name a machine run on the `mcp-base` image there; their
  packages are not imported into images first, as they are on the platform.
- Servers that keep files in AgentArea storage reach it through the platform's
  internal address, which a machine outside your cluster cannot reach.
- Isolation and egress on the machine are yours: the server runs under the
  machine's isolation setting (see [Isolation](#isolation)), and its traffic
  leaves through your network. AgentArea's egress rules for its own hosts do
  not apply there.
- A credentialed pull needs Docker with a local socket (`unix://`); Podman, or
  a Docker engine reached over TCP, refuses a start that needs a credential.
- A machine holds a place under the workspace's cap until you revoke it, or
  until it has not been seen for 30 days (24 hours when it joined and never
  connected).
- Docker is the documented backend. A machine with `AGENTAREA_MCP_BACKEND=kubernetes`
  runs servers in its cluster's namespace instead.
