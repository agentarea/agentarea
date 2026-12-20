---
title: Run MCP servers on your own machines
type: guide
description: "Join your own Docker host to a workspace and run its MCP servers there: the machine dials out to AgentArea, nothing is opened in your network."
prerequisites:
  - /guides/mcp/add-a-hosted-server
related:
  - /guides/mcp/add-a-hosted-server
  - /guides/mcp/connect-a-private-server
last_updated: 2026-12-20
---

Do this when a workspace's MCP servers should run on hardware you control: next
to data that must not leave your network, on a host with a GPU, or under your
own resource limits. Each machine runs one `agentarea dataplane` process. It
dials **out** to the AgentArea API over a WebSocket and holds it open; AgentArea
starts, calls and stops the workspace's MCP servers through that socket. No
port is opened on the machine.

Once the workspace runs on its machines, every hosted MCP server of the
workspace starts on one of its connected machines, the least loaded one. When
none is connected, a call fails with `no data plane of this workspace is
connected`: AgentArea never falls back to running the server itself. Compute on
your machines is not metered or billed.

## Prerequisites

- Admin of the workspace: only admins create join tokens, see machines and
  change where the workspace runs.
- A Linux host with Docker, which can open outbound HTTPS to your AgentArea API.
- The `agentarea/agentarea-platform` image of the same version as your
  AgentArea.

## Steps

<Steps titleSize="h3">
  <Step title="Create a join token">
    A join token admits any number of machines until it expires or you revoke
    it. It is shown once.

    ```bash
    curl -s -X POST "$AGENTAREA_URL/v1/workspaces/$WORKSPACE/dataplanes/join-tokens" \
      -H "Authorization: Bearer $AGENTAREA_TOKEN" -H "Content-Type: application/json" \
      -d '{"name": "office", "expires_at": "2027-01-31T00:00:00Z"}'
    ```

    Or with the CLI: `agentarea dataplane-tokens create --data '{"name": "office"}'`.
    Keep the `token` from the answer (`aadpj_...`).
  </Step>

  <Step title="Run the machine">
    The machine starts MCP servers as sibling containers on a Docker network,
    and must sit on that network to reach them. On the first start it trades the
    join token for a key of its own and writes it to its state directory; later
    starts use the key, so keep the state volume.

    ```yaml
    # compose.yaml on the machine
    services:
      dataplane:
        image: agentarea/agentarea-platform:<version>
        command:
          - dataplane
          - --api=https://api.example.com
          - --join=${AGENTAREA_JOIN_TOKEN}
          - --name=office-1
          - --label=zone=office
        user: "0"   # drives the Docker socket
        restart: unless-stopped
        environment:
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
      -e AGENTAREA_MCP_BACKEND=docker -e AGENTAREA_MCP_NETWORK=agentarea-mcp \
      -v /var/run/docker.sock:/var/run/docker.sock \
      -v agentarea-dataplane:/var/lib/agentarea/dataplane \
      agentarea/agentarea-platform:<version> \
      dataplane --api https://api.example.com --join "$AGENTAREA_JOIN_TOKEN" --name office-1
    ```

    The `AGENTAREA_MCP_*` limits of the Docker backend (`AGENTAREA_MCP_MAX_CONTAINERS`,
    `AGENTAREA_MCP_MEMORY`, `AGENTAREA_MCP_CPU` and their maximums) apply on the
    machine as they do on the platform. The machine logs `data plane connecting`
    and reconnects with backoff when the socket drops.
  </Step>

  <Step title="Check that it is connected">
    ```bash
    curl -s "$AGENTAREA_URL/v1/workspaces/$WORKSPACE/dataplanes" \
      -H "Authorization: Bearer $AGENTAREA_TOKEN"
    ```

    The machine is listed with `"connected": true`, its labels and version.
  </Step>

  <Step title="Run the workspace on its machines">
    ```bash
    curl -s -X PUT "$AGENTAREA_URL/v1/workspaces/$WORKSPACE/dataplanes/execution" \
      -H "Authorization: Bearer $AGENTAREA_TOKEN" -H "Content-Type: application/json" \
      -d '{"execution": "dataplanes", "selector": {"zone": "office"}}'
    ```

    The selector is optional: with one, only machines whose labels match all of
    it are used. Servers already running stay where they are until they stop;
    each start after this lands on a machine. `{"execution": "platform"}` moves
    the workspace back.
  </Step>
</Steps>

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

Revoke a machine and its socket drops at once; its key is refused from then on,
and the process stops instead of retrying:

```bash
curl -s -X DELETE "$AGENTAREA_URL/v1/workspaces/$WORKSPACE/dataplanes/$DATAPLANE_ID" \
  -H "Authorization: Bearer $AGENTAREA_TOKEN"
```

Revoke the join token (`DELETE .../dataplanes/join-tokens/$TOKEN_ID`) to admit
no new machines; machines that already joined keep their keys.

When a machine disconnects, the servers it ran are started again elsewhere on
their next call. When it connects again, it removes the servers it still runs
that were moved away meanwhile.

## Limits

- Servers given as an image run as they are. Servers given as an `npx` or
  `uvx` command run on the `mcp-base` image on the machine; their packages are
  not imported into images first, as they are on the platform.
- Servers that keep files in AgentArea storage reach it through the platform's
  internal address, which a machine outside your cluster cannot reach.
- Isolation and egress on the machine are yours: the server runs under the
  machine's runtime and isolation setting (`AGENTAREA_MCP_ISOLATION`), and its
  traffic leaves through your network. AgentArea's egress rules for its own
  hosts do not apply there.
- A credentialed pull needs Docker with a local socket (`unix://`); Podman, or
  a Docker engine reached over TCP, refuses a start that needs a credential.
- Docker is the documented backend. A machine with `AGENTAREA_MCP_BACKEND=kubernetes`
  runs servers in its cluster's namespace instead.
