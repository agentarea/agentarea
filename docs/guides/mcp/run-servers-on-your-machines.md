---
title: Run MCP servers on your own machines
type: guide
description: "Join your own Docker host to a workspace and run its MCP servers there: the machine dials out to AgentArea, nothing is opened in your network."
prerequisites:
  - /guides/mcp/add-a-hosted-server
related:
  - /guides/mcp/add-a-hosted-server
  - /guides/mcp/connect-a-private-server
  - /guides/agents/run-a-harness-on-your-machine
last_updated: 2026-12-21
---

Do this when a workspace's MCP servers should run on hardware you control: next
to data that must not leave your network, on a host with a GPU, or under your
own resource limits. Each machine runs one `agentarea dataplane` process. It
dials **out** to the AgentArea API over a WebSocket and holds it open; AgentArea
starts, calls and stops the workspace's MCP servers through that socket. No
port is opened on the machine.

A machine has roles: it hosts MCP servers (`--role mcp`, the default), runs the
turns of harness clients bound to it (`--role harness`, see [Run a harness on
your machine](/guides/agents/run-a-harness-on-your-machine)), or both, with one
key and one socket. Only machines with the `mcp` role take MCP servers.

Once the workspace runs on its machines, every hosted MCP server of the
workspace starts on one of its connected machines, the least loaded one. When
none is connected, a call fails with `no data plane of this workspace is
connected`: AgentArea never falls back to running the server itself. Compute on
your machines is not metered or billed.

## Prerequisites

- A deployment with data planes turned on: `AGENTAREA_MCP_TUNNEL_SECRET` set
  ([Configuration](/self-host/configuration), Workspace machines).
  Without it, creating a join token answers `409` "data planes are not enabled
  on this deployment".
- Admin of the workspace: only admins create join tokens, see machines and
  change where the workspace runs.
- A Linux host with Docker, which can open outbound HTTPS to your AgentArea API.
- gVisor (`runsc`) registered as a Docker runtime, or `AGENTAREA_MCP_ISOLATION=standard`
  on the machine. See [Isolation](#isolation).
- The `agentarea/agentarea-platform` image of the same version as your
  AgentArea.

## Steps

<Steps titleSize="h3">
  <Step title="Create a join token">
    A join token admits machines until it expires, you revoke it, or it has
    admitted `max_uses` of them (no limit when unset). Every machine it admits
    carries its `labels`; the workspace chooses machines by these. It is shown
    once.

    ```bash
    curl -s -X POST "$AGENTAREA_URL/v1/workspaces/$WORKSPACE/dataplanes/join-tokens" \
      -H "Authorization: Bearer $AGENTAREA_TOKEN" -H "Content-Type: application/json" \
      -d '{"name": "office", "labels": {"zone": "office"}, "max_uses": 3, "expires_at": "2027-01-31T00:00:00Z"}'
    ```

    Or with the CLI: `agentarea dataplane-tokens create --data '{"name": "office", "labels": {"zone": "office"}}'`.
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
  </Step>

  <Step title="Check that it is connected">
    ```bash
    curl -s "$AGENTAREA_URL/v1/workspaces/$WORKSPACE/dataplanes" \
      -H "Authorization: Bearer $AGENTAREA_TOKEN"
    ```

    The machine is listed with `"connected": true`, its version, its `roles`
    and `harnesses`, its `labels` and its `reported_labels`: what it says of itself (`--label key=value` on
    the machine). Reported labels are shown only; the workspace never selects a
    machine by them, so a machine cannot place itself where it was not meant
    to run. Change a machine's labels with
    `PUT .../dataplanes/$DATAPLANE_ID/labels` and `{"labels": {"zone": "lab"}}`,
    or `agentarea dataplanes set-labels`.
  </Step>

  <Step title="Run the workspace on its machines">
    ```bash
    curl -s -X PUT "$AGENTAREA_URL/v1/workspaces/$WORKSPACE/dataplanes/execution" \
      -H "Authorization: Bearer $AGENTAREA_TOKEN" -H "Content-Type: application/json" \
      -d '{"execution": "dataplanes", "selector": {"zone": "office"}}'
    ```

    The selector is optional: with one, only machines whose labels (the ones
    admins set) match all of it are used. Servers already running stay where they are until they stop;
    each start after this lands on a machine. `{"execution": "platform"}` moves
    the workspace back.
  </Step>
</Steps>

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
servers it ran are started again elsewhere on their next call. A machine back
within those 30 seconds keeps them. When it connects again later, it removes the
servers it still runs that were moved away meanwhile.

## Limits

- The first start of an image on a machine waits for its download. A start
  that runs out of time leaves the download running; the next start uses the
  image once it is there.
- Servers given as an image run as they are. Servers given as an `npx` or
  `uvx` command run on the `mcp-base` image on the machine; their packages are
  not imported into images first, as they are on the platform.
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
