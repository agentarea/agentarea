package mcpserver

import (
	"runtime/debug"
	"strings"
)

// Platform identity (platform_mcp.server_identity).
const (
	PlatformName         = "AgentArea"
	PlatformInstructions = `AgentArea runs the user's organization of AI agents and holds the apps and APIs it has connected: MCP servers and OpenAPI connections, with credentials kept by AgentArea and every call checked against the organization's policies.

Finding a tool
- Before you tell the user a tool or an integration is missing, or ask them to install or connect one, call tools_search. It searches every app connected to AgentArea that is ready to use.
- Query with the action in two or three words, such as "create issue", "refund" or "send message". Words are matched against tool names and descriptions, not app names, and filler words only add noise. To search one app, pass connector: the exact connector name or connector_id from an earlier result. searched_connectors: 0 means no connector has that name, so search again without it.
- Each result has connector_id, connector, tool, inputSchema and call_with. Run it with the tool call_with names, tools_call_read for a read-only one and tools_call for any other: pass connector (the connector_id), tool and arguments; no separate schema lookup is needed.
- A tool that sends a file takes the file's path. To send a file of yours, call tools_upload_url, PUT the bytes to its upload_url with its headers, and pass the file it returned as the path; nothing is added to the workspace's files.
- Apps that still wait for sign-in are not searched. If nothing matches, look at connections_list before you say the app is not connected.
- Either may return action_required: the user has to connect or sign in to that app. Give the user its url and call again after they say it is done. confirmation_required, from tools_call, means the tool is destructive: ask the user, then call again with confirm=true.
- A result with is_error whose text starts "Tool call refused:" was stopped by the organization's policy or by the person asked to approve it. Tell the user the reason. Do not look for another tool to get around it. A call that needs approval waits until a person decides.

Folders
- A folder (projects_list) holds files, and apps such as a board or a calendar may be shared into it. At a folder link's address each app's tools are listed here under its name, and a tool with a view opens the app in the chat; elsewhere find them with tools_search. For live data such as meetings, plans, statuses and tasks, use the app before reading files; files hold documents and exports.
- Read a file's text with workspace_files_read. A URL from workspace_files_get_url needs this connection's bearer token: a web fetch without it fails.

Handing work to agents
- runs_start gives a task to one of the organization's agents (agents_list shows them). A run works in the background for minutes or hours: follow it with runs_get and runs_get_events, steer it with runs_send_command, answer its questions with runs_send_input.
- Runs held for a person's approval: runs_list_pending_escalations, then runs_resolve_escalation. inbox_list shows everything waiting on a person.

Workspaces
- When a tool has a workspace argument, pass a slug or id from workspaces_list; if there are several and the task does not say which, ask the user.
- Agents, skills, MCP servers, triggers, streams and policies can be created and changed here. Change policies, members and secrets only when the user asks.`
	ClientInstructions = `These are the tools an organization gave this client on AgentArea: MCP servers, APIs and skills, with credentials kept by AgentArea and every call checked against the organization's policies.

If tools_search is listed, call it before you tell the user a tool is missing or ask them to connect one. Query with the action in two or three words, such as "create issue" or "refund"; words match tool names and descriptions, not app names. Run a result with the tool its call_with names (tools_call_read or tools_call), passing connector (the result's connector_id), tool and arguments; the result carries the inputSchema. To send a file of yours through a tool that takes a file's path, call tools_upload_url, PUT the bytes to its upload_url with its headers, and pass the file it returned. action_required means the user has to connect or sign in through the url it returns; confirmation_required means ask the user, then call again with confirm=true. A result whose text starts "Tool call refused:" was stopped by policy: tell the user the reason instead of working around it.`
	platformTitle       = "AgentArea"
	platformDescription = "Build, run and govern AI agents on AgentArea: create agents and skills, start and " +
		"steer runs, connect MCP servers and OpenAPI tools, wire triggers and event streams, " +
		"and manage providers, models, secrets, members and policies across your workspaces."
	platformWebsite = "https://docs.agentarea.ai"
)

// Identity is what every AgentArea MCP endpoint reports about itself, under
// its own name and instructions.
func Identity(apiURL, name, instructions string) Info {
	version := "(unknown)"
	if bi, ok := debug.ReadBuildInfo(); ok {
		version = strings.TrimPrefix(bi.Main.Version, "v")
	}
	return Info{
		Name: name, Title: platformTitle, Description: platformDescription, Version: version,
		WebsiteURL: platformWebsite, Instructions: instructions,
		Icons: []Icon{{Src: strings.TrimRight(apiURL, "/") + "/static/icons/agentarea.svg", MimeType: "image/svg+xml", Sizes: []string{"any"}}},
	}
}
