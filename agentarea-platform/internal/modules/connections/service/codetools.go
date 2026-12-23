package service

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/agentarea/agentarea/agentarea-platform/api/contract"
)

// CodeMethod is one method of a code toolset as a run offers it.
type CodeMethod struct {
	Method      string
	Description string
	Parameters  map[string]any
}

// CodeToolset is a code toolset (agentarea/<name>) and its methods.
type CodeToolset struct {
	Namespace   string
	Description string
	Methods     []CodeMethod
}

// ShortName is the namespace's last segment (Toolset.name).
func (t CodeToolset) ShortName() string {
	return t.Namespace[strings.LastIndex(t.Namespace, "/")+1:]
}

// ToolName is the model-facing name of a method: the toolset's name when it
// has one method, else <toolset>_<method> (Toolset.get_tool_definitions).
func (t CodeToolset) ToolName(method string) string {
	if len(t.Methods) == 1 {
		return t.ShortName()
	}
	return t.ShortName() + "_" + method
}

func obj(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }

// sandboxToolsets are the code toolsets runs executes in the task's sandbox
// (file_toolset.py, shell_toolset.py).
func sandboxToolsets() []CodeToolset {
	return []CodeToolset{
		{Namespace: "agentarea/files", Description: "Write, list and find files in this task's working directory, " +
			"the same files the shell sees; read them with read_file. Use the shell for binary files.", Methods: []CodeMethod{
			{Method: "save_file", Description: "Write text to a file in the working directory. Text only: " +
				"produce .pdf, .xlsx, images and other binary files with a program in the shell.",
				Parameters: obj(map[string]any{
					"contents":  str("The full text to write."),
					"file_name": str("Path relative to the working directory, e.g. summary.md."),
					"overwrite": map[string]any{"type": "boolean", "default": true, "description": "Replace an existing file; false refuses to."},
				}, "contents", "file_name")},
			{Method: "list_files", Description: "List the files in the working directory.",
				Parameters: obj(map[string]any{"pattern": map[string]any{"type": "string", "default": "*",
					"description": "Glob over paths relative to the working directory, e.g. *.csv; * lists all."}})},
			{Method: "search_files", Description: "Find files in the working directory whose path matches a glob.",
				Parameters: obj(map[string]any{"pattern": str("Glob over paths relative to the working directory, e.g. outputs/*.md.")}, "pattern")},
		}},
		{Namespace: "agentarea/shell", Description: "Run bash commands in an isolated sandbox. Each command runs to the end before " +
			"you get its result, and processes it leaves in the background (&, nohup) are stopped when it returns, " +
			"so the shell cannot do anything later on its own.", Methods: []CodeMethod{
			{Method: "bash", Description: "Run a bash command and return stdout, stderr, and the exit code.",
				Parameters: obj(map[string]any{
					"command": str("The bash command to run. It starts in the task's working directory; use paths relative to it, " +
						"such as report.md. Files at its top level and under outputs/ go out with your answer; files in other folders " +
						"stay with the task only, so keep downloads and intermediate files in one. The sandbox may be recreated between messages " +
						"and only the working directory is kept: a file written outside it, such as in ~ or /tmp, does not reach the task " +
						"and is gone by the next message. " +
						"Chain steps with && or put them in a script."),
					"timeout_seconds": map[string]any{"type": []any{"integer", "null"}, "default": nil,
						"description": "Seconds the command may run before it is stopped. Omit for the default; asking for more " +
							"than the sandbox allows returns an error naming the maximum."},
				}, "command")},
		}},
	}
}

const codeDescription = "Call the agent's connections from TypeScript the agent writes: many calls, loops and filters " +
	"in one step, with only the result in the conversation. Every call is still checked, approved, priced and logged on its own."

// runtimeToolsets are the code toolsets runs executes itself, outside the
// sandbox (context_toolset.py, web_toolset.py, media_toolset.py).
func runtimeToolsets() []CodeToolset {
	return []CodeToolset{
		{Namespace: "agentarea/context", Description: "The workspace's files: the organization library and the projects' " +
			"folders (projects/<project id>/). Read them, and save files of this task into them.", Methods: []CodeMethod{
			{Method: "list_org_files", Description: "List the workspace's files. These are the organization's durable " +
				"shared files and the projects' folders, distinct from your own task files (the files tool).",
				Parameters: obj(map[string]any{"prefix": map[string]any{"type": "string", "default": "",
					"description": "Only paths starting with this; empty lists all."}})},
			{Method: "read_org_file", Description: "Read a text file of the workspace.",
				Parameters: obj(map[string]any{"path": str("Path as list_org_files returns it.")}, "path")},
			{Method: "save_org_files", Description: "Save files of this task into the workspace's files, any size or " +
				"type: a file the shell made, a file a tool returned (inputs/tool-outputs/...). A run in a project saves " +
				"into the project under projects/<project id>/. A new path needs no base_version. To replace a file, " +
				"pass the version the last save or a refusal gave as base_version; a file changed since is refused, " +
				"not overwritten.",
				Parameters: obj(map[string]any{"files": map[string]any{"type": "array", "maxItems": 100,
					"items": obj(map[string]any{
						"from":         str("Path of the file in this task's working directory."),
						"path":         str("Path in the workspace's files, e.g. projects/<project id>/wiki/index.md."),
						"base_version": str("Version of the file being replaced; omit for a new file."),
					}, "from", "path")}}, "files")},
		}},
		{Namespace: "agentarea/code", Description: codeDescription, Methods: []CodeMethod{
			{Method: "run", Description: "Run TypeScript that calls this agent's connections. Each connection is an object on `tools`; " +
				"a method takes one object of arguments and returns a promise. Do a whole job in one script: loop over pages, filter, join " +
				"and count in code, and return only what you need to read, not raw answers. Make calls that do not depend on each other at " +
				"once with Promise.all; one script may make up to 200.\n" +
				"- Answers are parsed JSON, or text. Their shape is not declared: when you do not know it, first return one item.\n" +
				"- A call that fails or is refused throws a ToolError; its message says why. Do not repeat a refused call.\n" +
				"- A returned value too long for the conversation is saved whole as a file of the task; you get its path and a preview, " +
				"and the shell can work on it.\n" +
				"- describe(\"words\") returns the full declarations of the methods that match; console.log is shown to you as well.\n" +
				"- Standard JavaScript only: no network, files, imports or timers. The clock stands still while the script runs.",
				Parameters: obj(map[string]any{
					"code": str("The body of an async function, in TypeScript: use await and return, no imports or exports."),
				}, "code")},
		}},
		{Namespace: "agentarea/web", Description: "Search the web and read web pages into the conversation.", Methods: []CodeMethod{
			{Method: "fetch_webpage", Description: "Read a public web page (HTML, text or JSON) and return its text and links. " +
				"Binary content (images, PDFs, archives) is refused; download it with the shell.",
				Parameters: obj(map[string]any{
					"url":             str("Full http(s) URL of the page."),
					"timeout_seconds": map[string]any{"type": "number", "default": 15.0, "description": "Seconds to wait for the page."},
				}, "url")},
			{Method: "search_web", Description: "Search the public web; returns titles, links and snippets.",
				Parameters: obj(map[string]any{
					"query":       str("What to search for, as you would type it."),
					"max_results": map[string]any{"type": "integer", "default": 8, "description": "How many results, 1 to 20."},
				}, "query")},
		}},
		{Namespace: "agentarea/media", Description: "Generate images and videos with the workspace's image and video models; " +
			"the files are saved to the task workspace.", Methods: []CodeMethod{
			{Method: "generate_image", Description: "Generate an image from a text prompt and save it to the task workspace.",
				Parameters: obj(map[string]any{
					"prompt": str("What the image shows."),
					"size": map[string]any{"type": []any{"string", "null"}, "default": nil,
						"description": "Optional WIDTHxHEIGHT hint such as 1024x1536."},
				}, "prompt")},
			{Method: "generate_video", Description: "Start generating a video from a text prompt; returns a job id for get_video. " +
				"Generation takes minutes: poll get_video with the job id.",
				Parameters: obj(map[string]any{
					"prompt":       str("What the video shows."),
					"duration":     map[string]any{"type": []any{"integer", "null"}, "default": nil, "description": "Length in seconds."},
					"resolution":   map[string]any{"type": []any{"string", "null"}, "default": nil, "description": "Resolution such as 720p."},
					"aspect_ratio": map[string]any{"type": []any{"string", "null"}, "default": nil, "description": "Aspect ratio such as 16:9."},
				}, "prompt")},
			{Method: "get_video", Description: "Check a video job; once it is done the video is saved to the task workspace.",
				Parameters: obj(map[string]any{"job_id": str("The job id generate_video returned.")}, "job_id")},
		}},
		{Namespace: "agentarea/llm", Description: "Call one of the models this agent may use with a prompt and task files, " +
			"or ask a decision model; the answer comes back or is saved to the task workspace.", Methods: []CodeMethod{
			{Method: "call", Description: "One call to a chat model, without tools: a prompt, optionally images and PDFs from the task workspace " +
				"and a JSON Schema the answer must match. Returns the answer, or with output writes it to that file and returns a short line.",
				Parameters: obj(map[string]any{
					"model":  str("The model to call: one this agent may use, by its instance name, its model's name or its id."),
					"prompt": str("The user message."),
					"system": map[string]any{"type": []any{"string", "null"}, "default": nil, "description": "A system prompt."},
					"files": map[string]any{"type": []any{"array", "null"}, "items": map[string]any{"type": "string"}, "default": nil,
						"description": "Task workspace paths of images (PNG, JPEG, GIF, WebP) and PDFs to attach, as read_file reads them: " +
							"at most 8 images and 20 PDF pages in all, a PDF at most 10 pages."},
					"schema": map[string]any{"type": []any{"object", "null"}, "default": nil,
						"description": "A JSON Schema the answer must match; the answer is then JSON, and one that does not match is an error."},
					"output": map[string]any{"type": []any{"string", "null"}, "default": nil,
						"description": "A task workspace path to write the answer to instead of returning it."},
					"reasoning_effort": map[string]any{"type": []any{"string", "null"}, "default": nil,
						"description": "A reasoning level the model takes, such as low or high; replaces the model's configured reasoning budget."},
					"reasoning_max_tokens": map[string]any{"type": []any{"integer", "null"}, "default": nil,
						"description": "A reasoning token budget, for a provider that takes one; replaces the model's configured reasoning level."},
					"max_tokens": map[string]any{"type": []any{"integer", "null"}, "default": nil,
						"description": "The most tokens the answer may take."},
				}, "model", "prompt")},
			{Method: "decide", Description: "Ask a decision model questions about a state; returns one answer per question, as JSON. " +
				"With output writes the answers to that file and returns its path and size.",
				Parameters: obj(map[string]any{
					"model": str("The decision model to ask: one this agent may use, by its instance name, its model's name or its id."),
					"state": map[string]any{"type": []any{"array", "object"}, "description": "What the questions are about: a list of state items " +
						`({"type": "text", "text": "..."}, ...) or an object.`},
					"files": map[string]any{"type": []any{"array", "null"}, "items": str("A task workspace path."), "default": nil,
						"description": "Task workspace files (PDFs whole, images) appended to state as items; state must then be a list. At most 15 MB together."},
					"questions": map[string]any{"type": "object", "description": "The questions by key. Each is " +
						`{"type": "choice", "instructions": "...", "criteria": {"<option>": "<when it applies>", ...}} or ` +
						`{"type": "score", "instructions": "...", "criteria": ["<what raises the score>", ...]}.`},
					"output": map[string]any{"type": []any{"string", "null"}, "default": nil,
						"description": "A task workspace path to write the answers to instead of returning them."},
				}, "model", "state", "questions")},
		}},
	}
}

// platformToolsets are the platform toolsets as the workspace-pinned MCP
// mount lists them (mcp-tools.json), one method per tool.
func platformToolsets() ([]CodeToolset, error) {
	tools, err := contract.LoadMCPTools()
	if err != nil {
		return nil, err
	}
	byName := map[string]*CodeToolset{}
	var order []string
	for _, t := range tools.PlatformPinned.Tools {
		ts, ok := byName[t.Toolset]
		if !ok {
			ts = &CodeToolset{Namespace: "agentarea/" + t.Toolset}
			byName[t.Toolset] = ts
			order = append(order, t.Toolset)
		}
		var params map[string]any
		if len(t.InputSchema) > 0 {
			if err := json.Unmarshal(t.InputSchema, &params); err != nil {
				return nil, fmt.Errorf("mcp-tools.json %s: %w", t.Name, err)
			}
		}
		if params == nil {
			params = obj(map[string]any{})
		}
		ts.Methods = append(ts.Methods, CodeMethod{Method: strings.TrimPrefix(t.Name, t.Toolset+"_"), Description: t.Description, Parameters: params})
	}
	out := make([]CodeToolset, 0, len(order))
	for _, name := range order {
		ts := byName[name]
		sort.SliceStable(ts.Methods, func(i, j int) bool { return ts.Methods[i].Method < ts.Methods[j].Method })
		out = append(out, *ts)
	}
	return out, nil
}

// CodeToolsets are the code toolsets a run may name, by namespace.
func CodeToolsets() (map[string]CodeToolset, error) {
	platform, err := platformToolsets()
	if err != nil {
		return nil, err
	}
	out := map[string]CodeToolset{}
	for _, t := range append(append(platform, sandboxToolsets()...), runtimeToolsets()...) {
		out[t.Namespace] = t
	}
	return out, nil
}
