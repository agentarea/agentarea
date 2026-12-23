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

// SystemPrompt is PromptBuilder.build_system_prompt.
func SystemPrompt(agentName, instruction, goal string, criteria []string, a2ui, chat bool, now time.Time) string {
	var kept []string
	for _, c := range criteria {
		if strings.TrimSpace(c) != "" {
			kept = append(kept, "- "+c)
		}
	}
	criteriaText := ""
	if len(kept) > 0 {
		criteriaText = "\n\n## Success Criteria\n\n" + strings.Join(kept, "\n")
	}
	prompt := strings.NewReplacer(
		"{agent_name}", agentName,
		"{agent_instruction}", instruction,
		"{goal_description}", goal,
		"{success_criteria}", criteriaText,
		"{started_at}", now.UTC().Format("2006-01-02 15:04"),
	).Replace(SystemPromptTemplate)
	if chat {
		prompt += ChatPromptSection
	}
	if a2ui {
		prompt += A2UIPromptSection
	}
	return prompt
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
