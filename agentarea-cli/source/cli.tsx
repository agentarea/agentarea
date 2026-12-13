#!/usr/bin/env node
import React from 'react';
import {render} from 'ink';
import meow from 'meow';
import {handleCliCommand} from './cli-commands.js';
import {setRuntimeWorkspace} from './services/apiRuntime.js';
import App from './app.js';

const cli = meow(
	`
	Usage
	  $ agentarea [command]

	Commands
	  (no command)              Interactive TUI mode
	  login                     Sign in through the browser (OAuth + PKCE)
	  logout [--all]            Sign out of this API's host (--all: every host)
	  <resource> <verb> [args]  Run any resource action (agents, tasks,
	                            policies, access, mcp-servers, mcp-instances,
	                            providers, models, triggers, workspace,
	                            projects, skills, clients, ...)
	  <resource>                List a resource's verbs
	  agents list               Interactive agents view
	  tasks submit <agentId> <description>   Submit a task
	  tasks watch <agentId> <taskId>         Stream task events (SSE)
	  workspace use <slug>      Save the workspace later commands run in
	  files sync <dir> [prefix] Upload a folder into workspace storage; only
	                            files whose content changed are sent
	                            (--exclude=a,b skips names or paths)
	  init [dir]                Scaffold a bundle folder (agentarea.yaml +
	                            agents/<name>.md) in dir (default: .);
	                            --org scaffolds an organization (teams:) and
	                            one team folder
	  deploy [dir]              Deploy a bundle folder: show the plan, confirm,
	                            then create or update its agents. The install
	                            is recorded in .agentarea/deployments.json and
	                            the next deploy updates it (--dry-run,
	                            --plan-json, --set, --target <name>, --into,
	                            --yes). A folder whose agentarea.yaml has
	                            teams: deploys each team to its workspace
	                            (--only-team <name>)
	  convert [dir|file]        Rewrite a bundle v1 folder, or a v1 bundle
	                            file (schema_version 0.1.0), as v2 on disk:
	                            one connections section (kind: mcp or
	                            openapi), agents' and projects' connections,
	                            tool:conn: policy targets. deploy converts a
	                            v1 folder in memory before it sends it
	  connect codex|claude      Connect a harness to its client bundle
	                            (creates the client if it does not exist)
	  mcp sync                  Same, addressing an existing client by id
	                            (--client <id>, --target codex|claude)
	  api <operationId>         Escape hatch: call any operation by operationId
	  api --list                List all raw operationIds

	Options
	  --token         Bearer token (or use AGENTAREA_TOKEN env var)
	  --api-url       API server URL (default: AGENTAREA_API_URL, else the saved
	                  config, else https://api.agentarea.ai; for a local stack use
	                  --api-url http://localhost:8000). A stored sign-in is
	                  only sent to the host it was issued for
	  --workspace     Workspace slug for this command (overrides the one saved
	                  with 'workspace use')
	  --name          Client name to resolve or create (default: <host>-<harness>)
	  --alias         Local MCP server name in the harness (default: agentarea)
	  --mcp           MCP instance (name or id) to attach to the client
	  --no-login      Skip the harness's own OAuth step after wiring it up
	  --scope         project = write ./.codex/config.toml (codex) or the
	                  project scope (claude); user = the harness's own global
	                  config (default: project)
	  --client        Existing client id for 'mcp sync'
	  --target        mcp sync: the harness, codex or claude (default: codex)
	                  deploy: a target name from agentarea.yaml's targets:;
	                  deploys to its workspace with its setup values
	                  (--set still wins)
	  --data          JSON request body (api / tasks submit)
	  --query         JSON query params (api)
	  --path          JSON path params (api)
	  --list          List operationIds (api)
	  --dry-run       Print the deploy plan and stop (deploy)
	  --plan-json     Print the plan as JSON and stop; exits 1 on blocking
	                  issues, never prompts (deploy)
	  --set           Setup value as key=value; repeatable (deploy)
	  --org           Scaffold an organization instead of one bundle (init)
	  --only-team     Deploy only this team of an organization folder (deploy)
	  --into          Bundle install id or name to deploy into; overrides
	                  AGENTAREA_BUNDLE_ID and .agentarea/deployments.json (deploy)
	  --yes           Deploy without asking for confirmation (deploy)

	Examples
	  $ agentarea-cli --token=eyJ...
	  $ AGENTAREA_TOKEN=eyJ... agentarea-cli
	  $ agentarea-cli agents list --workspace=acme --token=eyJ...
	  $ agentarea-cli api --list
	  $ agentarea-cli init my-agent
	  $ agentarea-cli deploy my-agent --set model=<instance-id> --yes
	  $ agentarea-cli deploy my-agent --target prod --plan-json
	  $ agentarea-cli api listAgentsV1AgentsGet
	  $ agentarea-cli api getAgentV1AgentsAgentIdGet --path='{"agent_id":"abc"}'
`,
	{
		importMeta: import.meta,
		allowUnknownFlags: true,
		flags: {
			token: {
				type: 'string',
			},
			// No default here: an absent flag falls through to AGENTAREA_API_URL
			// and the saved config (apiRuntime.getApiBaseUrl).
			apiUrl: {
				type: 'string',
			},
			workspace: {
				type: 'string',
			},
			scope: {
				type: 'string',
				default: 'project',
			},
			name: {
				type: 'string',
			},
			alias: {
				type: 'string',
			},
			mcp: {
				type: 'string',
			},
			login: {
				type: 'boolean',
				default: true,
			},
			client: {
				type: 'string',
			},
			target: {
				type: 'string',
			},
			data: {
				type: 'string',
			},
			query: {
				type: 'string',
			},
			path: {
				type: 'string',
			},
			list: {
				type: 'boolean',
			},
			dryRun: {
				type: 'boolean',
			},
			planJson: {
				type: 'boolean',
			},
			into: {
				type: 'string',
			},
			org: {
				type: 'boolean',
			},
			onlyTeam: {
				type: 'string',
			},
			set: {
				type: 'string',
				isMultiple: true,
			},
			yes: {
				type: 'boolean',
			},
		},
	},
);

const token = cli.flags.token || process.env['AGENTAREA_TOKEN'];
setRuntimeWorkspace(cli.flags.workspace);
const command = cli.input[0];
const subcommand = cli.input[1];

// If a command is provided, handle it directly
if (command) {
	handleCliCommand(command, subcommand, {
		token: cli.flags.token,
		apiUrl: cli.flags.apiUrl,
		scope: cli.flags.scope,
		name: cli.flags.name,
		alias: cli.flags.alias,
		mcp: cli.flags.mcp,
		login: cli.flags.login,
		client: cli.flags.client,
		target: cli.flags.target,
		data: cli.flags.data,
		query: cli.flags.query,
		path: cli.flags.path,
		list: cli.flags.list,
		args: cli.input,
		rawFlags: cli.flags as Record<string, unknown>,
	}).catch(error => {
		console.error('CLI command failed:', error);
		process.exit(1);
	});
} else {
	// No command provided - launch TUI mode
	render(<App token={token} apiUrl={cli.flags.apiUrl} />);
}
