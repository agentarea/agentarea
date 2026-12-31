package domain

import (
	"fmt"
	"strings"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

// FirstMessageIsTheTask replaces the goal in the system prompt when the run's
// input is the pinned first user message.
const FirstMessageIsTheTask = "The user's messages in this conversation are the task. The first one stays in view for " +
	"the whole run; act on the latest one, with the earlier ones as its context."

// ChatPromptSection is for a run people follow in a messenger's chat.
const ChatPromptSection = `
# Progress in the chat

People follow this run in a chat while you work. In the same turn as your tool calls, write one short sentence that says what you are looking up or doing, in the language of their message and in plain words, without tool names. The next one replaces it and your answer replaces them all, so keep anything they need for the answer. When you need no tools, just answer.
`

// roleHeading ends the platform's part of the prompt; nothing an agent or a project wrote comes before it.
const roleHeading = "# Your role"

// Prompt is what a run's system prompt is made of.
type Prompt struct {
	// AgentName and Role are who the agent is: its instruction, its skills, then its projects' instructions.
	AgentName, Role string
	// Contract is how this run may interact with people.
	Contract string
	// Inputs names the files the run starts with, "" without any.
	Inputs string
	// Goal says what the task is; the task's own text is the first user message.
	Goal       string
	Criteria   []string
	A2UI, Chat bool
	StartedAt  time.Time
}

// SystemPrompt goes from the general to the particular: the platform's rules, the agent's role with its
// skills, its projects' instructions, then this run.
func SystemPrompt(p Prompt) string {
	parts := []string{PlatformRules, p.Contract}
	if p.Chat {
		parts = append(parts, ChatPromptSection)
	}
	if p.A2UI {
		parts = append(parts, A2UIPromptSection)
	}
	parts = append(parts, roleHeading, "You are "+p.AgentName+".", p.Role,
		"# This run", "<env>\nThis run started at "+p.StartedAt.UTC().Format("2006-01-02 15:04")+" UTC.\n</env>", p.Inputs, p.Goal)
	var criteria []string
	for _, c := range p.Criteria {
		if strings.TrimSpace(c) != "" {
			criteria = append(criteria, "- "+c)
		}
	}
	if len(criteria) > 0 {
		parts = append(parts, "## Success Criteria", strings.Join(criteria, "\n"))
	}
	kept := parts[:0]
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, "\n\n") + "\n"
}

// WithProjectInstructions is the agent's instruction, then what its projects tell every agent, root first:
// who the agent is, then where it works, the nearest project last.
func WithProjectInstructions(instruction string, projects []string) string {
	if len(projects) == 0 {
		return instruction
	}
	block := "<project_instructions>\n" + strings.Join(projects, "\n") + "\n</project_instructions>"
	if instruction == "" {
		return block
	}
	return instruction + "\n\n" + block
}

// SkillCatalog is SkillCatalogBuilder.build_catalog.
func SkillCatalog(skills []api.Skill) string {
	if len(skills) == 0 {
		return ""
	}
	lines := []string{
		"\n\n## Available Skills",
		"Skills provide specialized instructions for specific tasks.",
		"When a task matches a skill's description, use the `activate_skill` tool to load its full instructions.\n",
	}
	for _, s := range skills {
		desc := s.Description
		if desc == "" {
			desc = "No description"
		}
		lines = append(lines, fmt.Sprintf("- **%s**: %s", s.Name, desc))
	}
	return strings.Join(lines, "\n")
}

// WrapSkillContent is an activated skill's instructions as the model reads them.
func WrapSkillContent(name, body string, files []string) string {
	out := `<skill_content name="` + name + "\">\n" + body
	if len(files) > 0 {
		out += "\n\nSkill files:\n"
		for _, f := range files {
			out += "- " + f + "\n"
		}
	}
	return out + "</skill_content>"
}

// PyListRepr renders a string list the way Python's repr does.
func PyListRepr(items []string) string {
	parts := make([]string, len(items))
	for i, s := range items {
		if strings.Contains(s, "'") && !strings.Contains(s, `"`) {
			parts[i] = `"` + s + `"`
		} else {
			parts[i] = "'" + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), "'", `\'`) + "'"
		}
	}
	return "[" + strings.Join(parts, ", ") + "]"
}
