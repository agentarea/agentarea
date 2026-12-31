package service

import "github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/domain"

// CodeCatalogue is get_code_tools_metadata over the code toolsets a run
// executes: the sandbox toolsets and the platform toolsets an agent may carry.
type CodeCatalogue struct{}

var _ CodeTools = CodeCatalogue{}

// codePlanes are the platform toolsets' planes (@toolset plane=); a toolset
// with no plane is not offered to agents (agentarea/tools and
// agentarea/workspace_files register no agent toolset).
func codePlanes() map[string]string {
	return map[string]string{
		"agentarea/agents": "build", "agentarea/runs": "operate", "agentarea/task_definitions": "operate",
		"agentarea/skills": "build", "agentarea/projects": "build", "agentarea/clients": "federate",
		"agentarea/members": "govern", "agentarea/policies": "govern", "agentarea/triggers": "build",
		"agentarea/streams": "build", "agentarea/stream_events": "operate", "agentarea/inbox": "operate",
		"agentarea/mcp_servers": "build", "agentarea/connections": "build", "agentarea/apps": "build", "agentarea/providers": "build",
		"agentarea/models": "build", "agentarea/secrets": "build", "agentarea/audit": "observe",
		"agentarea/network": "observe", "agentarea/workspace_config": "build", "agentarea/messages": "operate",
	}
}

// codeGroups put the platform toolsets into the packs an agent's form turns on
// together (@toolset group=). Toolsets that hand out access, keys or rules are
// a pack of their own, apart from the ones that build things.
func codeGroups() map[string]string {
	return map[string]string{
		"agentarea/runs": "tasks", "agentarea/task_definitions": "tasks", "agentarea/stream_events": "tasks",
		"agentarea/inbox": "tasks", "agentarea/messages": "tasks",
		"agentarea/agents": "platform", "agentarea/skills": "platform", "agentarea/projects": "platform",
		"agentarea/triggers": "platform", "agentarea/streams": "platform", "agentarea/connections": "platform",
		"agentarea/mcp_servers": "platform", "agentarea/apps": "platform", "agentarea/models": "platform",
		"agentarea/network": "platform", "agentarea/workspace_config": "platform",
		"agentarea/members": "access", "agentarea/policies": "access", "agentarea/secrets": "access",
		"agentarea/providers": "access", "agentarea/clients": "access", "agentarea/audit": "access",
	}
}

func ref(s string) *string { return &s }

const webNamespace = "agentarea/web"

func sandboxCodeToolsets() []CodeToolset {
	method := func(name, display, effect, desc string) CodeToolMethod {
		return CodeToolMethod{Name: name, DisplayName: display, Description: desc, Effect: ref(effect)}
	}
	return []CodeToolset{
		{Name: "agentarea/files", DisplayName: "File Operations", Category: "utility", Plane: ref("runtime"), Group: ref("sandbox"),
			Description: "Write, list and find files in this task's working directory, " +
				"the same files the shell sees; read them with read_file. Use the shell for binary files.",
			RequiresUserConfirmation: true, Methods: []CodeToolMethod{
				method("list_files", "List files", "read", "List the files in the working directory."),
				method("save_file", "Write a file", "write", "Write text to a file in the working directory. Text only: "+
					"produce .pdf, .xlsx, images and other binary files with a program in the shell."),
				method("search_files", "Find files", "read", "Find files in the working directory whose path matches a glob."),
			}},
		{Name: "agentarea/shell", DisplayName: "Shell", Category: "utility", Plane: ref("runtime"), Group: ref("sandbox"),
			Description: "Run bash commands in an isolated sandbox. Each command runs to the end before " +
				"you get its result, and processes it leaves in the background (&, nohup) are " +
				"stopped when it returns, so the shell cannot do anything later on its own.",
			RequiresUserConfirmation: true, Methods: []CodeToolMethod{
				method("bash", "Run commands", "destructive", "Run a bash command and return stdout, stderr, and the exit code."),
			}},
		{Name: "agentarea/context", DisplayName: "Organization Context", Category: "utility", Plane: ref("runtime"), Group: ref("library"),
			Description: "The workspace's files: the organization library and the projects' folders. " +
				"Read them, and save files of the task into them.",
			Methods: []CodeToolMethod{
				method("list_org_files", "List company files", "read", "List the workspace's files the agent may read."),
				method("read_org_file", "Read company files", "read", "Read a text file of the workspace."),
				method("save_org_files", "Save to company files", "write", "Save files of this task into the workspace's files or a project's folder."),
			}},
		{Name: webNamespace, DisplayName: "Web Tools", Category: "information", Plane: ref("runtime"), Group: ref("web"),
			Description:              "Search the web and read web pages into the conversation.",
			RequiresUserConfirmation: true, Methods: []CodeToolMethod{
				method("fetch_webpage", "Read web pages", "read", "Read a public web page (HTML, text or JSON) and return its text and links. "+
					"Binary content (images, PDFs, archives) is refused; download it with the shell."),
				method("search_web", "Search the web", "read", "Search the public web; returns titles, links and snippets."),
			}},
		{Name: "agentarea/media", DisplayName: "Media Generation", Category: "media", Plane: ref("runtime"), Group: ref("media"),
			Description: "Generate images and videos with the workspace's image and video models; " +
				"the files are saved to the task workspace.",
			Methods: []CodeToolMethod{
				method("generate_image", "Generate images", "write", "Generate an image from a text prompt and save it to the task workspace."),
				method("generate_video", "Generate videos", "write", "Start generating a video from a text prompt; returns a job id for get_video."),
				method("get_video", "Collect a finished video", "write", "Check a video job; once it is done the video is saved to the task workspace."),
			}},
		// In no group: it is refused without a list of models, which only the API can give it.
		{Name: llmToolset, DisplayName: "Model Calls", Category: "llm", Plane: ref("runtime"),
			Description: "Call one of the models this agent may use with a prompt and task files, or ask a decision model; " +
				"the answer comes back or is saved to the task workspace.",
			Methods: []CodeToolMethod{
				method("call", "Call a model", "write", "One call to a chat model: a prompt, optionally images and PDFs from the task workspace and a JSON Schema for the answer."),
				method("decide", "Ask a decision model", "write", "Ask a decision model questions about a state; returns one answer per question."),
			}},
	}
}

// Metadata is every toolset, the sandbox's first, then the platform's in registration order.
func (CodeCatalogue) Metadata() []CodeToolset {
	out := sandboxCodeToolsets()
	planes, groups := codePlanes(), codeGroups()
	for _, ts := range domain.ClientPlatformToolsets() {
		plane, ok := planes[ts.Namespace]
		if !ok {
			continue
		}
		methods := make([]CodeToolMethod, len(ts.Methods))
		for i, m := range ts.Methods {
			methods[i] = CodeToolMethod{Name: m.Name, DisplayName: m.DisplayName, Description: m.Description, Effect: ref(m.Effect)}
		}
		out = append(out, CodeToolset{Name: ts.Namespace, Description: ts.Description, DisplayName: ts.DisplayName,
			Category: "platform", Plane: ref(plane), Group: ref(groups[ts.Namespace]), Methods: methods})
	}
	return out
}

// Names are the toolsets' namespaces.
func (c CodeCatalogue) Names() []string {
	md := c.Metadata()
	out := make([]string, len(md))
	for i, ts := range md {
		out[i] = ts.Name
	}
	return out
}
