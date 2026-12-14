# agentarea-cli

Interactive CLI for Agent Management using Ink. Authenticate, discover agents, submit tasks, and monitor real-time execution output via Server-Sent Events (SSE).

## Features

- 🔐 **Authentication**: Secure login with token persistence in OS keychain
- 👥 **Agent Discovery**: List and filter available agents by status and capabilities
- 📋 **Task Submission**: Submit tasks with configurable parameters to agents
- 🔄 **Real-time Streaming**: Monitor task execution with live output streaming via SSE
- ⌨️ **Interactive CLI**: Responsive Ink-based interface with keyboard navigation
- 🛡️ **Error Handling**: Graceful error handling with user-friendly messages

## Installation

```bash
# Install globally
npm install --global agentarea-cli

# Or run locally
npm install
npm run build
npm start
```

## Quick Start

```bash
$ agentarea login --api-url=http://localhost:8000
# Opens the browser to sign in (OAuth + PKCE)

$ agentarea-cli

# Then: Select an agent and submit a task
[?] Select agent: Agent-1 (online)
[?] Task title: Run Analysis
[?] Parameters: {"dataset": "data.csv"}

# Finally: Watch real-time output
Running analysis...
Processing: 50%
✓ Analysis complete!
```

## Usage

### Login

```bash
$ agentarea login --api-url=http://localhost:8000
# Signs in through the browser (OAuth + PKCE)
# Token stored securely in OS keychain

$ agentarea logout
# Signs out of the current API's host; --all signs out of every host
```

Every command resolves the API the same way: `--api-url`, else
`AGENTAREA_API_URL`, else the saved config, else `https://api.agentarea.ai`. For a local stack pass
`--api-url http://localhost:8000` or set `AGENTAREA_API_URL`. Each
API origin (scheme, host, port) keeps its own sign-in, so signing in to one host
leaves the others signed in, and a token is only ever sent to the origin it was
issued for. A command against a host with no sign-in asks you to run
`agentarea login --api-url=<that host>`.

### Deploy a bundle folder

A bundle folder deploys a team of agents into one workspace. `agentarea init`
writes a starting point:

```text
my-team/
├── agentarea.yaml      # name, schema_version, setup, and what to include
└── agents/my-team.md   # front matter = configuration, body = system prompt
```

```yaml
# agentarea.yaml
name: my-team
schema_version: 2
setup:
  model: {label: Model instance, required: true}
agents: {include: ./agents/*.md}
connections: {include: ./connections/*.yaml} # MCP servers and API connections
targets: # optional: one entry per workspace you deploy to
  dev: {workspace: my-team-dev}
  prod: {workspace: my-team, setup: {model: claude-sonnet-5-5}}
```

```bash
$ agentarea init my-team
$ agentarea deploy my-team                 # show the plan, confirm, install
$ agentarea deploy my-team --dry-run       # show the plan only
$ agentarea deploy my-team --plan-json     # the plan as JSON, for CI checks
$ agentarea deploy my-team --target prod --yes
```

The plan names the bundle it creates or updates (with who deployed it last and
from which git commit) and lists, per agent, its skills, connections and
delegates. Files under `.agentarea/` are never sent.

Each file under `connections/` is one MCP server (`kind: mcp`) or one API
connection (`kind: openapi`); an agent lists the ones it calls under
`connections:` in its front matter, and a policy names a connection's tool
`tool:conn:<connection>:<tool>`.

### Convert a bundle v1 folder

Bundle v1 (`schema_version: 1`) listed MCP servers under `mcp:` and API
connections under `openapi:`. The platform reads only v2. `agentarea deploy`
converts a v1 folder in memory before it sends it and says so;
`agentarea convert [dir]` rewrites the folder on disk:

- `mcp:` and `openapi:` become one `connections:` section, and each MCP server
  or API connection file, or inline entry, gets its `kind`;
- an agent's `mcp:` and `openapi:` become its `connections:`, a project's
  `mcp:` its `connections:`;
- a policy target `tool:mcp:…` or `tool:openapi:…` becomes `tool:conn:…`;
- `schema_version` becomes `2`.

A v2 folder is left as it is. The CLI refuses to convert a folder where an MCP
server and an API connection share a key, as v2 keys are one set.

`agentarea convert <file>` converts a bundle file: the one-document form an
import link or the catalog serves, v1 with `schema_version: 0.1.0`. Its `mcps`
and `openapi` lists become one `connections` list, MCP servers first, each with
its `kind`; an agent's `mcps` and `openapi` and a project's `mcp` become their
`connections`; policy targets and `schema_version` change as in a folder.

After a deploy the CLI records the install in `.agentarea/deployments.json`,
one entry per API URL and workspace, without secrets. The next deploy updates
that install, so renaming the bundle in `agentarea.yaml` renames it instead of
creating a second one. Commit the file if your team and CI should deploy into
the same bundle. Without it, pass the bundle explicitly:

- `--into <bundle>` (install id or name) wins over everything else;
- `AGENTAREA_BUNDLE_ID` is the same for CI;
- otherwise the entry in `.agentarea/deployments.json` is used.

If a bundle with the folder's name already exists and nothing says to deploy
into it, a terminal asks first; a non-interactive run fails until `--into` is
passed. If the recorded bundle was deleted, a terminal offers to create it
again.

`--target <name>` takes the workspace and setup values of that entry in
`targets:`; `--set key=value` still wins over the target's setup. A folder with
the old `agent.yaml` layout still deploys, with a warning.

A folder whose `agentarea.yaml` has `teams:` is an organization: it deploys
several bundles, one per team, each into the workspace its `teams:` entry gives
it. `agentarea init --org <dir>`
scaffolds one, `--only-team <name>` deploys a single team, and `--plan-json`
prints `{"<team>": <plan>}`. Teams include org-level shared files by their path
from the org root (for example `./shared/connections/telegram.yaml`); the CLI uploads
only the shared files each team includes.

### List Agents

After login, select "List Agents" to:

- View all available agents
- See agent status (online/offline/busy)
- View agent capabilities
- Filter by status or search by name

### Submit Task

After selecting an agent:

1. Enter task title
2. Provide task description (optional)
3. Configure parameters
4. Confirm submission

### Monitor Execution

Once task is submitted:

- Real-time stdout/stderr output displayed
- Progress indicators updated
- Status changes shown
- Completion or failure reported

## Configuration

Create a `.env` file based on `.env.example`:

```bash
# API Configuration
AGENTAREA_API_URL=http://localhost:3000
AGENTAREA_API_TIMEOUT=30000
AGENTAREA_MAX_RETRIES=3

# Logging
AGENTAREA_LOG_LEVEL=info

# UI
AGENTAREA_THEME=auto
```

## Development

```bash
# Install dependencies
npm install

# Watch mode
npm run dev

# Build
npm run build

# Test
npm test

# Lint and format
npm run test
```

## Architecture

```
source/
├── cli.tsx              # CLI entry point with meow parser
├── app.tsx              # Main application component
├── components/          # Ink UI components
├── services/            # API clients and business logic
├── hooks/               # React hooks for state management
├── utils/               # Utility functions
└── types/               # TypeScript type definitions
```

## API Requirements

The CLI expects the following API endpoints:

### Authentication

`agentarea login` uses the API's OAuth authorization server
(`/.well-known/oauth-authorization-server`): PKCE sign-in in the browser, and
the token endpoint to refresh an expiring access token.

### Agents

- `GET /agents` - List available agents
- `GET /agents/{agentId}` - Get agent details
- `GET /agents/{agentId}/capabilities` - Get agent capabilities

### Tasks

- `POST /tasks` - Submit a new task
- `GET /tasks` - List tasks
- `GET /tasks/{taskId}` - Get task details
- `DELETE /tasks/{taskId}` - Cancel a task
- `GET /sse/tasks/{taskId}` - SSE stream for task output

## Authentication

Credentials are stored securely:

- **macOS**: Keychain
- **Linux**: Secret Service (requires `libsecret`)
- **Windows**: Credential Manager

Token is automatically:

- Retrieved on app startup
- Refreshed before expiration
- Cleared on logout

## Keyboard Shortcuts

| Key    | Action           |
| ------ | ---------------- |
| ↑/↓    | Navigate options |
| Enter  | Select/Submit    |
| q      | Back to menu     |
| Escape | Cancel           |
| Ctrl+C | Exit CLI         |

## Testing

```bash
# Run all tests
npm test

# Watch mode
npm run test -- --watch

# With coverage
npm run test -- --coverage
```

## Troubleshooting

### "Cannot find module"

```bash
npm install
npm run build
```

### Keychain errors

```bash
# Linux: Install libsecret
sudo apt-get install libsecret-1-dev

# Then rebuild
npm rebuild
```

### API connection errors

1. Check AGENTAREA_API_URL in .env
2. Verify API server is running
3. Check network connectivity
4. Enable debug logging: `AGENTAREA_LOG_LEVEL=debug`

## License

Licensed under the Apache License 2.0 — see [LICENSE.md](../LICENSE.md) for details.

## See Also

- [Feature Specification](../specs/001-ink-cli/spec.md)
- [Implementation Plan](../specs/001-ink-cli/plan.md)
- [API Contracts](../specs/001-ink-cli/contracts/)
- [Data Model](../specs/001-ink-cli/data-model.md)
