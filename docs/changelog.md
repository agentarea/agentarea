---
title: Changelog
description: Notable AgentArea features, fixes, and compatibility changes by release.
---

# Changelog

All notable changes to AgentArea will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

<Info>
Stay up to date with the latest AgentArea releases, bug fixes, and new features.
</Info>

## [Unreleased]

### Added
- **An agent is given single company files.** In the agent's settings, **Company files** opens all of them or the files and folders you choose, each to read or to change; in a bundle it is `files` of the toolset `agentarea/context`. Every list, read and save asks the authorization graph. Existing agents keep every file. See [The file model](/concepts/sandbox/the-file-model#which-files-an-agent-reaches).
- **Tiles of apps on the dashboard.** Under the board, each person arranges tiles of their apps: **Edit** adds, removes and moves them. An app gives tiles in three sizes (`tiles` in `app.yaml`), one for each question it answers. **Build a new one** hands a description to the assistant. An administrator can show a tile to everyone. Pins take the new kind `tile`. `tile` in `app.yaml` still works, as one medium tile. See [Build an app](/guides/mcp/build-an-app).
- **Apps and live pages look like AgentArea.** They get its colors, in both themes, and its font.
- **An app shows where its numbers come from.** Beside an app or a live page are the connections it is made from: the logo, why the app reads it (`why` in `app.yaml`), when it answered and how many rows. Each opens the records it gave. A narrow screen has them in a line at the bottom, and a tile has the logos beside its title. Pages can link to tasks, events, the app's other screens, their sources, and web addresses that are in the data. Answers are kept for five minutes in the tab, so the next screen of an app opens at once. See [Build a live page](/guides/mcp/build-a-live-page#link-to-where-a-number-comes-from).
- **An app has a readable link.** `/w/<workspace>/apps/shop-pulse/open` in place of an id: from the directory's name with `agentarea deploy`, else from the app's name, or `slug` in `apps_publish`. It does not change when the app is renamed, and links by id keep working. `GET /v1/workspaces/{workspace}/connections/{id}` takes the slug too, and an MCP connection's answer has `slug`. See [Build an app](/guides/mcp/build-an-app).
- **`agentarea deploy` publishes apps.** The section `apps` of a folder takes directories with `app.yaml` and its pages. Their `uses` name the bundle's connections, so one folder gives the same app to several businesses, each with its own accounts. A redeploy publishes a new version only when something changed, and a project's `apps` open it to the project's members. See [Deploy from a folder](/guides/agents/deploy-from-a-folder#apps).
- **A personal connection is given to people one by one.** Its **Access** tab lists the members of the workspace, and whoever added the connection turns it on for some of them; everyone else still cannot use it. Removing a person from the workspace takes back what they were given. `PUT` and `DELETE /v1/workspaces/{workspace}/connections/{id}/people/{user_id}`.
- **A connection lists the events it sends.** An MCP server that offers MCP Events shows them on the **Events** tab: what each one is and when it comes. Add the connection as a source of a stream to receive them.
- **An app reads your connections, and is pinned where you look.** An app without data of its own names the connections it reads and why, or the workspace itself (`agentarea`: tasks, schedules, streams, inbox), and reads as whoever opens it, with tools that change nothing. Your own app opens at once; somebody else's asks you first. It runs no container. It can have several screens and a small view. The pin of an app or a page now offers the sidebar, the dashboard and the overview of all workspaces, for you or, for an administrator, for everyone. `apps_publish` takes `files` in place of `app_yaml` and `screen_html`. See [Build an app](/guides/mcp/build-an-app).
- **Apps from a request.** Ask the workspace's assistant, or Claude, for an app and get a link to it: an app with its own tables, screen, history and versions, all on one shared runtime. **Apps** has **New app**, and an app built this way has **Change with an agent**. The new `agentarea/apps` toolset does the work; each app is a connection, so projects, policies and agents treat it like any other. See [Build an app](/guides/mcp/build-an-app).
- **Infrastructure.** A new page under **Control** lists the workspace's own machines: which are online, what each can run and what runs on it. A workspace admin adds a machine there with a ready command, or revokes one. The proxies that connections leave through moved to the same page from **Settings**; the old address leads there.
- **An app's customers connect their own accounts.** An API connection that signs in with OAuth can work through an account of each end user (`accounts: "end_user"`). `POST /v1/workspaces/{workspace}/connections/{id}/connect-sessions` gives a link for one customer; they sign in on an AgentArea page and return to the app, which confirms the account. A task with that `end_user_id` then works through that customer's account and no other. The connection's **Access** page lists the accounts.
- **An app's customers connect on the app's own address.** `AGENTAREA_MCP_CONNECT_HOSTS` gives a workspace a host such as `connect.example.com`: its connect links, the pages and the provider's redirect are on that host, without AgentArea's name. It takes the app's own OAuth client; the **Access** page shows the redirect URI to allow. See [configuration](/self-host/configuration).
- **A connection for customers needs nobody to sign in to it first.** `POST /v1/workspaces/{workspace}/connections/openapi/from-catalog/{item}` takes `accounts: "end_user"` in place of `credentials`, for a catalog API that signs in: the connection makes connect links at once. Customers sign in with your OAuth app when you send its `client_id` and `client_secret`, else with the installation's.
- **A sign-in that has no refresh token is kept.** A catalog API whose provider renews a long-lived token instead, as Instagram and Threads do, declares it as `long_lived_token` in its OAuth profile. AgentArea renews the token once half its life has passed, when the connection is used.
- **An HTML page is pinned, opened full size and edited.** A page in **Files** can be pinned to your sidebar beside the pinned apps, handed to an agent with **Change with an agent**, or edited as code. `PUT /v1/workspaces/{workspace}/me/pins` takes the new kind `page`, whose `ref` is the file's path.
- **An HTML file can be a live dashboard.** A page in **Files** declares read-only tools of the workspace's connections and calls them each time it is opened, as the person looking at it and after they allow it. No model runs. See [Build a live page](/guides/mcp/build-a-live-page).
- **A task opens at the side.** Clicking a task in a list, on the dashboard, on a trigger or in a project shows it in a panel next to the page; the arrow keys go through the list, Esc closes it, and the full page is one click away.
- **An app is connected on its catalog card.** A key, a sign-in and a hosted MCP server are set up in the card in **Explore**, and a sign-in comes back to the same card.
- The dashboard API gives `daily_tasks`: for each of the last 30 days, how many tasks were completed and how many failed or were blocked.
- **A skill opens on what it does and who has it**, and is given to an agent from there. Its files moved to a tab.
- **The API logs who did what.** Every request to the API writes one `http request` line: the person or API key, the workspace, the client's address, the route, the status and the bytes sent. Reads are in it, which the audit trail never recorded. Every audit event is copied to the log as `audit event`, and a request to an address inside a network that somebody chose as `outbound destination refused`. See [Observability](/self-host/observability).
- **`agentarea block-user <user id> --reason <why>`** shuts a person out in one step: every session, API key and token they hold is refused from the next request on, and they cannot sign in. `--undo` lets them back in. Both are recorded in the audit trail.
- **An API connection can send files.** An operation whose spec takes a file (`multipart/related`, `multipart/form-data`, or a binary body) is offered as a tool, and the agent gives the file's path where the API takes its bytes: AgentArea streams the file to the API, for up to 30 minutes. In a task that is one of the task's files. An MCP client uploads its file with the new `tools_upload_url` (sent within a day, by the caller alone, and never among the workspace's files) or names a workspace file it may read. A call that was cut off is not sent again by itself. An existing connection offers such operations after its tools are refreshed. A task on a connected machine cannot send files yet.
- **A harness shows how much of its subscription is left.** The page of a Codex or Claude Code client says what is left of the five hours and of the week and when they reset, as the CLI reported when a task last ended; `plan_usage` in the client's API response. Update the machine that runs the CLI to see it. See [Run a harness on your machine](/guides/agents/run-a-harness-on-your-machine#see-what-is-left-of-the-subscription).
- A provider signed in with ChatGPT shows how much of the plan is left in each usage window and when it resets (`GET .../provider-configs/{config_id}/plan-usage`).
- MCP OAuth 2.0 authorization server support with per-user token issuance
- Compound MCP servers: aggregate multiple MCP servers behind a single endpoint
- MCP access token management API with scope-based permissions
- Skill membership model for fine-grained agent capability sharing
- OAuth link flow for connecting external MCP providers to workspaces
- A task webhook can subscribe to chosen event types with `webhook.events` (delegations, approvals, input requests, budget). Without it the webhook is sent the three terminal events, as before.
- A task can be given connections of either kind for one run with `parameters.connections`, a list of connection ids. An API connection selected this way is called on the starter's right, as an MCP server already was. The older names `mcps`, `mcp` and `mcp_servers` are still read; when more than one is sent, `connections` is used. The web app sends `connections`, and its task, agent and trigger pickers list connections of both kinds.
- A workspace machine can run the turns of a harness client (Codex, Claude Code or an ACP agent) as well as MCP servers. Only who manages the machine binds a client to it, approves what a CLI asks for there, or loosens a bound client. Turns without a command sandbox, which includes all of Claude Code's and ACP agents', need `--allow-unsandboxed` on the machine. See [Run a harness on your machine](/guides/agents/run-a-harness-on-your-machine). Releases attach the `agentarea` binary for Linux and macOS.
- A Markdown file is renamed from its name in the header, in **Files** and in a project's files. **New file** makes an "Untitled" note at once, with its name selected to type over.
- **A Telegram bot answers in groups.** It takes a message that mentions it or replies to it, marks it with 👀 and answers with a reply; the agent is told what was said there since it last answered. Other messages start nothing. Before, a bot ignored groups. See [Triggers](/concepts/integration/triggers).
- **An agent can run a saved task as a tool of its own.** Add it to the agent under **Team → Saved tasks**, as a tool of `type: "task"`, or with `tasks` on an agent of a bundle. The agent says what the run is about and waits for its result. A policy on `tool:task:<saved task id>` allows, denies or holds that one task for approval. See [Save a task](/guides/triggers/save-a-task#let-an-agent-run-it).
- **A task narrows its connections to some of their tools.** An item of `parameters.connections` may be `{"id": ..., "allowed_tools": [...]}`, for MCP servers and API connections alike, on a task, a saved task, a step and a trigger. In a bundle, tasks and steps list `connections` by key, as `- billing` or `- billing: [list_invoices]`. The task's resource picker ticks tools per connection.
- **A step of a task can wait for a person's approval.** An `approval` policy on `tool:task:<saved task id>` or `tool:agent:<agent id>` holds the step before it starts, however the task was started. A comment left when approving is added to what the step is asked.

### Changed
- **Free compute of a month is shown in the app.** Where the billing extension gives some to a workspace without a plan, the sidebar and Budgets show the share used and when it renews. Without a plan and money the workplace starts with what works at once: connect a service, add AgentArea to your Claude or ChatGPT, or connect a model of your own.
- **An extension can refuse to start a sandbox.** `ext.WorkloadHooks.SandboxStart` is asked before an external provider's sandbox is created or resumed for work. The agent is told the reason, and the command is not tried again.
- **A reached spend cap stops only what costs money.** Agents on a ChatGPT sign-in or on a harness client start and go on past it, with AgentArea's own tools and the connections that name no price: those declared free, and those on your own keys with no cost set. Paid models and priced tools are refused as before. A monthly cap of `0` now means "subscriptions only". See [Set a budget](/guides/governance/set-a-budget).
- **What an A2A client sends as message metadata no longer steers the run.** It is stored on the task under `a2a_client_metadata`. A client can still ask for human approval. To set run parameters, use the REST API.
- **An API connection's credentials go to its own host only.** An operation path that leads to another host is refused, and a spec kept on another host is fetched without them.
- **A connection's page starts with what it can do.** Its tools, who uses it, who has access and the error of its last call come first; addresses and ids are folded away.
- **The overview of all workspaces shows tasks by day, done and failed,** and puts the workspaces that need attention first, with the reason in words.
- **Events is one feed of the whole workspace.** What arrived and what agents did with it stand in one list: an event and the task it started are one row that unfolds. Streams are chosen at the side, a stream's sources and who reads it are above its events, and an event opens over the list. The old addresses of streams lead there.
- **The dashboard says what needs you and what agents did.** Each agent is shown by the task it is on or its latest one, beside spend and the next scheduled runs.
- A project is created in a dialog with a name and a description.
- **Policies decide the steps of a task too.** Before, steps started without asking the policy. A `deny` or `approval` rule that names a step's agent, and an `approval` on `*`, now stop or hold that step. Tasks already running keep going as they started.
- **A Telegram answer no longer ends with "Open in AgentArea".** The link stands where the reader has to go to the task: under a failure and under a question that waits for a person, which had none before.
- **A chat shows what the agent is doing in its own words.** In Telegram, Slack and Discord one line of progress says what the agent is looking up, in the language of the chat, and the next one replaces it. When the agent says nothing the line is the tool's title. Before, every call added `Using <tool name>...`.
- **A chat task is the message as written.** The text of a chat trigger is told to the agent beside the message instead of being put before it, so the task's title and transcript show what the person asked. A trigger that runs a saved task keeps the task's text first.
- **The files an MCP server keeps between runs stay where they were made.** A server starts with them only on the same machine and with the same image, command, state directory and environment variables; anywhere else it starts without them. Files not used for 30 days, and those of a deleted connection, are deleted. Files kept before this release belong to the first start after it.
- **`tools_call` is two tools.** On AgentArea's MCP server `tools_call_read` runs a connector's read-only tools and `tools_call` runs the rest; each refuses the other's and names the one to use. `tools_search` returns the right one in `call_with`. `tools_call` is now marked destructive, since it can run destructive tools. An MCP client that allows tools by name needs `tools_call_read` allowed too. A registered client with `call` turned off gets `call_read` turned off with it.
- **A stream trigger states how it fires.** Creating a stream trigger takes `mode`: `"each"` runs the agent once per event and takes no `batch`, `"digest"` runs it once per batch window and needs `batch`. It has no default: a request without it, or with a `batch` that contradicts it, is refused with 400, on `POST /triggers/`, in an agent's `triggers`, in `triggers_create_stream` and in a bundle schedule's `on` (`on.mode`, with `on.batch` for a digest). A cron trigger takes no `mode`. Existing triggers keep firing as they do; a trigger's response shows its `mode`, read from its batch, and a bundle redeploy that leaves `on.mode` out keeps it. Before, a stream trigger sent without `batch` fired one run per event, so a daily digest written as a stream trigger ran once for every item of its feed.
- `connections` is now a reserved task parameter. A task that already used a free-form `connections` key has it read as connection ids, and it is no longer shown to the model. An event's extracted parameters cannot set it.
- MCP manager proxy layer refactored for direct container routing (removed intermediate registry)
- Skill repository updated to support member-based access control
- Generic webhook triggers created from the trigger form get a signing secret and refuse unsigned requests. Existing generic webhooks keep accepting unsigned requests until a signing secret is generated for them.
- A Telegram trigger is saved only after Telegram accepts the webhook registration; a refused or unreachable registration fails the save with 502.
- Workspace billing routes moved under the workspace: `/v1/workspaces/{workspace}/billing/*`.

### Removed
- **`agentarea runner` and runner keys.** Codex, Claude Code and ACP agents now run on a workspace machine: `agentarea dataplane --login --role harness --harness codex`, then choose the machine on the client's page. Every runner key is deleted by the upgrade, `/v1/runner/connect` and `/v1/runner/whoami` are gone, and a machine still running `agentarea runner` has to join again. Its turns in progress fail.
- `GET /connections/{id}/files`, the **Download** button and `agentarea mcp files pull`: the files may hold logins and are no longer given out. `POST` on the same path adds files and `DELETE` deletes them.
- **One connection API.** An MCP server and an API connection are one entity, a connection, and every operation on one lives under `/v1/workspaces/{workspace}/connections`. The per-kind routes are gone, with no alias; move a client to the route on the right:

  | Before | Now |
  |---|---|
  | `GET\|POST /mcp-server-instances/`, `GET\|POST /openapi-connections/` | `GET /connections/?kind=mcp\|openapi` (answers `{"items", "total"}`), `POST /connections/` with `{"kind", "name", "description", "mcp"\|"openapi": {...}}` |
  | `GET\|PATCH\|DELETE /mcp-server-instances/{id}`, `/openapi-connections/{id}` | `GET\|PATCH\|DELETE /connections/{id}`; a kind's own fields sit under `mcp` or `openapi` in the body and the answer |
  | `.../{id}/verify`, `probe`, `test-auth`, `environment`, `oauth-links` (MCP), `/mcp-oauth-links/instance/{id}` | `/connections/{id}/verify`, `probe`, `test-auth`, `environment`, `oauth-links`; an API connection answers 422 |
  | `.../{id}/discover-tools`, `sharing`, `consumers`, `tool-policies` (either kind) | `/connections/{id}/discover-tools`, `sharing`, `consumers`, `tool-policies` |
  | `/mcp-server-instances/tool-policies` | `/connections/tool-policies` (answers `{"connections": [{"connection_id", "kind", "tools"}]}`) |
  | `/mcp-server-instances/with-spec`, `validate`, `validate-connection`, `check`, `health/containers` | `/connections/mcp/with-spec`, `validate`, `validate-connection`, `check`, `health/containers`; `with-spec` answers the connection |
  | `/openapi-connections/preview-spec`, `from-catalog/{item}` | `/connections/openapi/preview-spec`, `from-catalog/{item}`; connecting answers the connection |
  | `/projects/{id}/mcp-instances[/{id}]`, `/clients/{id}/mcp-instances[/{id}]`, `/clients/{id}/openapi-connections[/{id}]` | `/projects/{id}/connections[/{id}]`, `/clients/{id}/connections[/{id}]` |
  | `/projects/{id}/shares/mcp-instances/{id}` | `/projects/{id}/shares/connections/{id}` |
  | `/mcp-server-instances/{id}/oauth-link` (answered 501) | removed |

- **Per-kind platform tools.** The `agentarea/openapi_connections` toolset, the instance tools of `agentarea/mcp_servers` (`mcp_servers_list`, `_get`, `_create`, `_update`, `_delete_instance`, `_verify`), `clients_add/remove_mcp_instance`, `clients_add/remove_openapi_connection` and `projects_add/remove_mcp_instance` are removed. Use `connections_list`, `_get`, `_create`, `_update`, `_delete`, the new `connections_discover_tools`, `clients_add/remove_connection` and `projects_add/remove_connection`. The `mcp_servers` spec tools stay: a spec is a catalog definition, not a connection. `agentarea/connections` can now be given to agents too. Migration 00027 moves stored toolsets: an agent or client that carried `agentarea/openapi_connections` carries `agentarea/connections` instead, one that carried `agentarea/mcp_servers` also gains it, and a method stays off only where every toolset it came from had it off. Gaining `agentarea/connections` widens an `mcp_servers` holder to API connections too; that is intended, since one toolset now manages connections of both kinds. A deny or approval rule on those tools is moved (openapi_connections) or copied (mcp_servers and its instance tools) to the matching `connections` tool, so it keeps holding. An allow rule is left on its old name and not carried over, so nothing is allowed that was not before; the migration logs how many there are.
- The CLI's `mcp-instances` noun is replaced by `connections`; `projects` and `clients` `add-mcp`/`remove-mcp` are now `add-connection`/`remove-connection`.
- Tool names `mcp:<instance>:<tool>` and `openapi:<connection>:<tool>` are no longer stored. Migration 00027 renames any left in policies, open approvals and running tasks to `conn:<connection>:<tool>`; where a running task's approvers list both names for one tool, they are merged into the `conn:` one. A policy target written as `tool:mcp:…` or `tool:openapi:…` is still refused with 422. The run-time rename that let a run started before migration 00025 match both spellings is removed in #1227: no such run is left in any deployment.
- **Agent tool types `mcp` and `openapi`.** An agent names an MCP server or an API connection as `{"type": "connection", "name": "<connection id>"}`; its `settings.allowed_tools` is a list of `{"tool_name", "requires_user_confirmation"}` for either kind, and an API connection's `openapi_connection_id` setting is gone. A create or update that sends `"type": "mcp"` or `"type": "openapi"` is refused with 422 (`union_tag_invalid`), as is an `allowed_tools` entry given as a bare string. An agent's response, a preset and an export write only `connection`; an agent's response adds the connection's `kind` (`mcp` or `openapi`), or `missing: true` when the workspace does not see it. Migration 00025 already rewrote every stored agent, so no stored tool changes. The `kind` filter of the connection lookup by name is dropped as well: a connection named in a request is bound by its name across both kinds, and two connections of different kinds with one name are refused as ambiguous.
- **`agentarea convert`, bundle v1 and the `agent.yaml` layout.** `agentarea convert` is removed. A bundle v1 folder or file (`schema_version: 1` or `0.1.0`, with `mcp:`/`openapi:` sections or `mcps`/`openapi` lists) and a folder with `agent.yaml` and no `agentarea.yaml` are no longer read: the platform and `agentarea deploy` refuse them with the same errors as any other invalid bundle.

### Fixed
- **A connection to an MCP server stays signed in.** AgentArea registered itself with the server's sign-in service without asking to renew the sign-in, so a service that keeps to the registration, AgentArea's own included, gave no refresh token and the connection stopped when its first token ran out, often after an hour. Sign in again once to a connection that stopped this way.
- **A customer who withdrew access is asked to sign in again at once.** When a service refused a customer's token before its time was up, their account stayed active until the token ran out, and signing in again left them with two accounts. The token is now renewed on the first refusal; if that fails, the account is marked `reauth_required`.
- **A connect page on the app's own address no longer calls AgentArea's sign-in service** from the customer's browser.
- **`AGENTAREA_HTTP_PRIVATE_ALLOWLIST` admits a host name by its IPv4 range.** A range such as `192.168.0.0/16` matched only an address written in the URL, not a name that resolves into it.
- **The audit trail records the client's real address.** It kept the first `X-Forwarded-For` hop, which the sender writes; it now keeps the one your proxy appended. What people do on the site is recorded under their own address instead of the webapp server's.
- **A connection shows its service's logo everywhere.** An API connection made from the catalog wears the logo of its catalog card in the connections list, on its page, on agents, in folders, clients and pickers, and on the network map; the API returns it as `icon_url`. Tool calls in a task show the logo of the MCP server or API behind them, which no call did before. A remote MCP server without a logo of its own shows its site's icon, and one published on GitHub its owner's avatar. A service with none of these keeps its initials.
- **Refreshing an API connection's tools reads the catalog's current spec.** A connection made from the catalog kept the spec of the day it was made, so operations added to the catalog later never reached it. A connection whose item left the catalog keeps its stored spec.
- A monthly spend cap on a person counts what that person's runs spent. It was compared with the whole workspace's spend.
- A run waits when its model provider is down, over its rate, or out of the platform's credits, and goes on by itself, for up to `AGENTAREA_TASK_OUTAGE_WAIT_DEADLINE`. It used to fail after a few quick retries.
- Calls of one task on a ChatGPT sign-in name their conversation (`prompt_cache_key`), so the provider reuses the prompt it cached.
- A catalog agent whose tools a preset cannot read, such as a tool of an unknown type, is skipped when its registry syncs and listed among the sync's skipped items, instead of being stored and failing the whole presets list.
- Gemini models work with the AgentArea MCP server again: `inbox_list` no longer offers `""` as a `status` value, which made Gemini reject every request. Omit `status` to list every inbox status; an explicit `status: ""` is now refused.

---

## [0.8.0] - 2026-01-20

### Added
- **Skills System**: Reusable skill definitions that can be attached to agents across workspaces
- **Skill Sharing**: Workspace-scoped skill library with publish/subscribe model
- **MCP Auth Configs**: Store and manage authentication configurations per MCP server
- **Encrypted Secrets Store**: AES-256 encrypted secrets table for provider credentials
- **Warm Pool**: Pre-warmed agent container pool to reduce cold-start latency

### Changed
- **MCP Server Instances**: Full lifecycle management including start, stop, restart, and health monitoring
- **Container Health Checks**: Improved readiness probes with configurable retry backoff
- **Worker Configuration**: Temporal worker now supports dynamic activity registration

### Fixed
- **MCP Validation**: Resolved false-positive validation failures for SSE-based MCP servers
- **Container Networking**: Fixed DNS resolution race on multi-container MCP startup
- **Session Affinity**: Corrected sticky routing for long-running SSE connections

### Security
- **Secrets Encryption**: All provider API keys now encrypted at rest before database storage
- **Scope Validation**: MCP tool invocations validated against declared server scopes

---

## [0.7.0] - 2025-10-14

### Added
- **Event Triggers**: Webhook and scheduled triggers that launch agent tasks automatically
- **Webhook Endpoints**: Inbound webhook receiver with HMAC signature verification
- **A2A Protocol**: Agent-to-Agent communication following the Google A2A spec draft
- **A2A Auth**: Bearer token authentication for cross-agent task delegation
- **Well-Known Agent Descriptors**: `/.well-known/agent.json` endpoint for agent discovery
- **A2A Validation**: Request/response schema validation for inter-agent calls

### Changed
- **Task Events**: Extended event schema to include trigger source and parent task references
- **Router**: API router reorganized into domain groups (agents, mcp, triggers, a2a)

### Fixed
- **Trigger Deduplication**: Fixed duplicate task creation on rapid webhook delivery
- **Event Ordering**: Corrected out-of-order SSE events under high concurrency

---

## [0.6.0] - 2025-07-08

### Added
- **Temporal Workflows**: Full Temporal.io integration for durable agent task execution
- **Workflow Signals**: Support for `pause`, `resume`, and `cancel` signals on running tasks
- **Workflow Queries**: Real-time task status queries without polling the database
- **Activity Factory**: `make_agent_activities()` factory for composable workflow activities
- **LLM Provider Abstraction**: Unified interface across OpenAI, Anthropic, and compatible providers
- **Provider Specs & Configs**: Registry of supported LLM providers with per-workspace configuration
- **Model Specs & Instances**: Declare supported models and instantiate them per agent

### Changed
- **Agent Tasks**: Task execution moved from synchronous API handlers into Temporal workflows
- **Worker App**: Dedicated Temporal worker process separate from the API server
- **SSE Streaming**: Event streaming now sourced from Redis pub/sub backed by DB persistence

### Removed
- **Synchronous Task Execution**: Inline task execution removed; all tasks now go through Temporal

### Fixed
- **Workflow Replay**: Fixed non-determinism errors caused by datetime calls inside workflow code
- **Redis Reconnect**: Improved Redis client reconnect logic on transient connection drops

---

## [0.5.0] - 2025-04-22

### Added
- **MCP Server Manager (Go)**: Standalone Go service for MCP container orchestration and lifecycle
- **Container Validation**: Pre-launch validation of MCP server images and configurations
- **Health Monitoring**: Continuous health checks with automatic container restart on failure
- **MCP Proxy Routing**: HTTP proxy layer routing requests to the correct MCP container by workspace
- **Helm Charts**: Production-grade Kubernetes deployment charts for all platform services
- **Bootstrap Job**: One-shot Kubernetes job for initial platform provisioning

### Changed
- **MCP Provisioning**: MCP servers now run in isolated containers managed by the Go service
- **Configuration**: Centralized environment-based config with support for Kubernetes ConfigMaps and Secrets
- **Docker Compose**: Dev stack updated to include MCP manager service

### Fixed
- **Container Cleanup**: Orphaned containers now cleaned up on manager restart
- **Port Allocation**: Fixed port collision when multiple MCP servers started simultaneously

---

## [0.4.0] - 2025-01-30

### Added
- **Workspace Scoping**: All entities now scoped to workspaces via `WorkspaceScopedMixin`
- **UserContext**: `UserContext(user_id, workspace_id)` required across all repositories and services
- **Repository Factory**: `RepositoryFactory` provides workspace-scoped repository instances per request
- **DI Container**: Dependency injection container (`agentarea_common.di.container`) for singleton/factory registration
- **MCP Server Specifications**: Catalog of available MCP server types with schema validation
- **Workspace Configuration API**: Per-workspace settings for model defaults and resource limits
- **Real-time Task Events**: SSE endpoint streaming task lifecycle events to the frontend

### Changed
- **Database Schema**: Migration 001 baseline established; all tables include `workspace_id` foreign key
- **API Versioning**: All endpoints moved under `/v1/` prefix
- **Error Responses**: Standardized RFC 7807 problem detail format for all error responses

### Deprecated
- **Legacy Auth System**: Old authentication system replaced by Ory Hydra/Kratos (removed in v0.5.0)

### Fixed
- **Race Conditions**: Fixed concurrent agent creation under the same workspace
- **Migration Ordering**: Resolved Alembic dependency chain issues across multiple heads

---

## [0.3.0] - 2025-01-14

### Added
- **Ory Integration**: Ory Kratos for identity management and Ory Hydra for OAuth 2.0
- **Consent Flow**: OAuth consent page in the web app with session-based approval
- **MCP Integration**: Initial Model Context Protocol server management endpoints
- **Provider Configs**: Store LLM provider credentials per workspace
- **Interactive API Docs**: Swagger UI with request examples for all endpoints

### Changed
- **Authentication**: Replaced custom JWT handling with Ory session cookies and token introspection
- **Frontend**: Next.js app updated with Ory Elements React components for auth flows
- **Database**: Added indexes on `workspace_id` and `created_at` columns for common query patterns

### Removed
- **Legacy Auth Endpoints**: Custom `/auth/login` and `/auth/register` endpoints removed

### Fixed
- **Database Migrations**: Fixed migration ordering issues introduced in v0.2.x
- **Container Networking**: Resolved service discovery problems in Docker Compose
- **Redis Connection Pooling**: Fixed connection leak on high request volume

### Security
- **OAuth 2.0**: Full authorization code flow with PKCE via Ory Hydra
- **Rate Limiting**: Authentication endpoints protected by per-IP rate limiting
- **Audit Logging**: Auth events now written to structured audit log

---

## [0.2.1] - 2025-01-14

### Added
- **MCP Integration**: Enhanced Model Context Protocol server management
- **Docker Improvements**: Better container orchestration with health checks
- **API Documentation**: Interactive Swagger UI with comprehensive examples
- **Development Tools**: Hot reloading and debugging capabilities

### Changed
- **Performance**: Improved database query optimization
- **Error Handling**: More descriptive error messages and better logging
- **Authentication**: Enhanced JWT token management and refresh logic

### Fixed
- **Database Migrations**: Fixed migration ordering issues
- **Container Networking**: Resolved service discovery problems in Docker Compose
- **Memory Leaks**: Fixed Redis connection pooling issues

### Security
- **Dependencies**: Updated all dependencies to latest secure versions
- **Authentication**: Implemented rate limiting for authentication endpoints
- **Logging**: Removed sensitive data from application logs

---

## [0.2.0] - 2024-12-15

### Added
- **Multi-Agent Communication**: Basic agent-to-agent messaging framework
- **MCP Server Management**: Dynamic provisioning and lifecycle management
- **Real-time Events**: Redis-based event system for system coordination
- **Agent Templates**: Pre-built agent configurations for common use cases
- **CLI Tool**: Command-line interface for development and operations

### Changed
- **Database Schema**: Improved entity relationships and indexing
- **API Structure**: Refactored REST endpoints for better consistency
- **Configuration**: Environment-based configuration management

### Deprecated
- **Legacy Auth**: Old authentication system (will be removed in v0.3.0)

### Removed
- **Mock Services**: Removed development mock services
- **Legacy Endpoints**: Removed deprecated API endpoints

### Fixed
- **Race Conditions**: Fixed concurrent agent creation issues
- **Memory Usage**: Optimized agent state management
- **Connection Handling**: Improved database connection pooling

---

## [0.1.2] - 2024-11-20

### Added
- **Health Checks**: Comprehensive system health monitoring
- **Metrics Collection**: Basic Prometheus metrics integration
- **Container Logging**: Structured logging with JSON format

### Changed
- **Docker Images**: Optimized image sizes and build times
- **Database Performance**: Added indexes for common queries

### Fixed
- **Startup Issues**: Fixed service initialization order
- **Configuration Loading**: Resolved environment variable precedence
- **Network Timeouts**: Improved timeout handling for external services

---

## [0.1.1] - 2024-10-30

### Added
- **Basic Web Interface**: Simple React frontend for agent management
- **Agent Configuration**: JSON-based agent configuration system
- **Error Tracking**: Centralized error logging and reporting

### Changed
- **API Responses**: Standardized response format across all endpoints
- **Documentation**: Improved API documentation with examples

### Fixed
- **CORS Issues**: Fixed cross-origin request handling
- **Session Management**: Resolved session timeout problems
- **File Uploads**: Fixed multipart form data handling

---

## [0.1.0] - 2024-10-01

### Added
- **Initial Release**: Core AgentArea platform functionality
- **Agent Management**: Create, configure, and manage AI agents
- **REST API**: Comprehensive RESTful API for all operations
- **Authentication**: JWT-based authentication system
- **Database Integration**: PostgreSQL with SQLAlchemy ORM
- **Message Queue**: Redis-based message passing
- **Container Support**: Docker and Docker Compose setup
- **MCP Protocol**: Model Context Protocol integration
- **Documentation**: Basic setup and usage documentation

### Technical Details
- **Backend**: FastAPI with Python 3.11+
- **Database**: PostgreSQL 15+ with Alembic migrations
- **Cache/Queue**: Redis 7+ for messaging and caching
- **Container**: Docker with multi-stage builds
- **Proxy**: Traefik v3 for load balancing and SSL termination

---

## Release Types

<CardGroup cols={3}>
  <Card title="Major (X.0.0)" icon="rocket">
    Breaking changes, new architecture, major features
  </Card>

  <Card title="Minor (0.X.0)" icon="zap">
    New features, enhancements, backward compatible
  </Card>

  <Card title="Patch (0.0.X)" icon="wrench">
    Bug fixes, security updates, small improvements
  </Card>
</CardGroup>

## Categories

- **Added** for new features
- **Changed** for changes in existing functionality
- **Deprecated** for soon-to-be removed features
- **Removed** for now removed features
- **Fixed** for any bug fixes
- **Security** for vulnerability fixes

## Migration Guides

### Upgrading to v0.8.x

<Tabs>
  <Tab title="Breaking Changes">
    **Skills API:**
    - Skill endpoints moved to `/v1/skills/`
    - Agent tool configuration now references skill IDs instead of inline MCP configs

    **MCP Manager:**
    - MCP proxy registry replaced by direct container routing; remove `MCP_REGISTRY_URL` env var
    - `tools_config` field renamed to `tools` in agent configuration
  </Tab>

  <Tab title="Migration Steps">
    ```bash
    # 1. Backup your database
    pg_dump agentarea > backup_before_v0.8.sql

    # 2. Run migrations
    cd agentarea-platform/apps/api && alembic upgrade head

    # 3. Update MCP manager config
    # Remove MCP_REGISTRY_URL; set AGENTAREA_MCP_MANAGER_URL instead

    # 4. Restart all services
    make down-dev && make up-dev

    # 5. Verify health
    curl http://localhost:8000/health
    ```
  </Tab>

  <Tab title="Rollback Plan">
    ```bash
    # If issues occur, rollback:
    # 1. Stop services
    docker-compose down

    # 2. Restore database
    psql agentarea < backup_before_v0.8.sql

    # 3. Use previous version
    git checkout v0.7.0
    docker-compose up -d
    ```
  </Tab>
</Tabs>

### Upgrading to v0.2.x

<Tabs>
  <Tab title="Breaking Changes">
    **API Changes:**
    - Authentication endpoints moved from `/auth/` to `/v1/auth/`
    - Agent creation requires `template` field
    - Response format changed for error messages

    **Configuration:**
    - Environment variables now use `AGENTAREA_` prefix
    - Database URL format updated for connection pooling
  </Tab>

  <Tab title="Migration Steps">
    ```bash
    # 1. Backup your database
    pg_dump agentarea > backup_before_v0.2.sql

    # 2. Update configuration
    cp .env .env.backup
    # Update environment variables with new format

    # 3. Run migrations
    cd agentarea-platform/apps/api && alembic upgrade head

    # 4. Update API calls
    # Update your client code to use new endpoints

    # 5. Test thoroughly
    make test
    ```
  </Tab>

  <Tab title="Rollback Plan">
    ```bash
    # If issues occur, rollback:
    # 1. Stop services
    docker-compose down

    # 2. Restore database
    psql agentarea < backup_before_v0.2.sql

    # 3. Use previous version
    git checkout v0.1.2
    docker-compose up -d
    ```
  </Tab>
</Tabs>

## Deprecation Schedule

| Feature | Deprecated In | Removed In | Alternative |
|---------|---------------|------------|-------------|
| Legacy Auth System | v0.2.0 | v0.3.0 | Ory Kratos / Hydra |
| Inline MCP Tool Config | v0.7.0 | v0.9.0 | Skills System |
| Synchronous Task Execution | v0.6.0 | v0.6.0 | Temporal Workflows |

## Security Updates

Security fixes and improvements are documented in release notes. We follow responsible disclosure practices and address security issues promptly.

## Community Contributions

We welcome and appreciate all community contributions! If you've contributed to AgentArea, thank you for helping make the platform better for everyone.

To contribute to future releases:
- Check our [Contributing Guide](/contributing) for guidelines
- Look for "good first issue" labels on GitHub
- Join our [Discord community](/community) for support
- Submit pull requests for bug fixes and features

## Getting Help

<CardGroup cols={2}>
  <Card title="Upgrade Issues" icon="question-circle">
    If you encounter issues upgrading, check our [troubleshooting guide](/troubleshooting) or ask in Discord
  </Card>

  <Card title="Report Bugs" icon="bug">
    Found a bug in the latest release? [Report it on GitHub](https://github.com/agentarea/agentarea/issues)
  </Card>
</CardGroup>

---

<Note>
**Stay Updated**:
- Watch our [GitHub repository](https://github.com/agentarea/agentarea) for release notifications
- Follow [GitHub Discussions](https://github.com/agentarea/agentarea/discussions) for updates
- Subscribe to our release newsletter for detailed release notes
</Note>

---

*For older releases and detailed technical changes, see our [GitHub Releases](https://github.com/agentarea/agentarea/releases) page.*
