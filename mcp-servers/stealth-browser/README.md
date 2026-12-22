# stealth-browser

An anti-detection browser for agents, as an MCP server: [camoufox-mcp](https://www.npmjs.com/package/camoufox-mcp)
(Camoufox, a Firefox build that resists fingerprinting, MPL-2.0) behind the
mcp-base bridge, with the browser baked into the image.

Image: `ghcr.io/agentarea/agentarea-stealth-browser:<version>-<sha>`.

## Where it goes out

- **`HTTPS_PROXY` set:** the browser leaves through that proxy. Accepted forms:
  `http://user:password@host:port`, `http://host:port`, `socks5://host:port` <!-- pragma: allowlist secret -->
  (scheme defaults to `http`). Firefox ignores proxy variables, so `run.sh`
  hands the route to the browser through `settings.json` (with credentials) or
  `settings.noauth.json`. A password must be written as is, not URL-encoded.
- **Not set:** the browser leaves from the host's own address
  (`settings.direct.json`).

On AgentArea's hosts a server whose spec has `egress.required` starts only
with an egress exit, and the manager sets `HTTPS_PROXY` to that exit. On a
workspace's own machine the platform sets no proxy; put your own in the
connection as a secret `HTTPS_PROXY`.

WebRTC is blocked, so a page cannot learn the host's address around the proxy.
GeoIP is off: its database is not baked in.

## What it keeps

The session a page opens in by default starts from `/state/launch.json` and is
written back there every 30 seconds and at a stop: cookies and localStorage in Playwright's
`storageState` format. `/state` lasts between runs where the platform keeps a
server's files; elsewhere it is empty at every start. Ask for it with
`"state": {"path": "/state"}` in the spec of a connection that runs on a
workspace's own machine: a platform host refuses to start a server with it. Sessions opened with `create_session` are not kept.

## What the agent cannot do

The kept logins are a file in the container, and a page can talk an agent into
reading it. `guard.mjs` therefore refuses addresses other than `http`, `https`,
`data` and `about`, closes a page that got to one anyway, and does not offer
camoufox-mcp's tools that read or write files or settings (`save_session`,
`inject_context`, `reload_settings` and the like). Scripts still read what the
open site lets its own scripts read.

When a page asks to sign in, the answer carries a note, once per site: ask the
person to sign in through the task's **Browser** button instead of asking for a
password.

## Beside a task

`browser_view` shows the active page and passes on a person's clicks, keys and
address: the task's page in AgentArea opens it beside the conversation. Its
action `new` opens an address in a page of its own and starts the browser when
it is not running; `keep` writes the session to `/state/launch.json` now. It is
marked for apps only (`_meta.ui.visibility`), so agents are not offered it.

## Spec

`docker_image_url` = the image, json_spec
`{"type": "docker", "port": 8080, "resources": {"limits": {"memory": "2g", "cpu": "2.0"}}}`,
plus `"egress": {"required": true}` to forbid starting on a platform host
without an exit.

The browser needs about 2 GB. At the hosts' default of 512 MB the kernel kills
it as soon as it opens a page, and every tool answers "Target page, context or
browser has been closed". The host must allow the request: on a workspace's own
machine, `AGENTAREA_MCP_MAX_MEMORY` (and `AGENTAREA_MCP_MAX_CPU`) at least that
high. The image is about 5 GB, so its first start on a machine waits for the
download.

## Checks

`build-stealth-browser.yml` builds the image and runs `smoke.py` three times:
the real browser opens a page directly, through a proxy that demands the
route's credentials, and through a proxy without a login. Pushes happen on
`main` only.
