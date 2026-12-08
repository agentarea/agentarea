package domain

// ToolSafetyHint is _tool_safety_hint: "destructive" or "read-only" from a
// stored MCP tool's annotations, destructive winning; both the camelCase and
// the older snake_case spellings are read. Empty when neither is set.
func ToolSafetyHint(tool map[string]any) string {
	ann, _ := tool["annotations"].(map[string]any)
	switch {
	case Truthy(ann["destructiveHint"]) || Truthy(ann["destructive_hint"]):
		return "destructive"
	case Truthy(ann["readOnlyHint"]) || Truthy(ann["read_only_hint"]):
		return "read-only"
	}
	return ""
}

// ToolMaps are the stored tools that are objects.
func ToolMaps(tools []any) []map[string]any {
	out := make([]map[string]any, 0, len(tools))
	for _, t := range tools {
		if m, ok := t.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// ToolVisibility is who a stored MCP tool is for (MCP Apps _meta.ui.visibility):
// "model", "app" or both; a tool that does not say is for both.
func ToolVisibility(tool map[string]any) map[string]bool {
	meta, _ := tool["_meta"].(map[string]any)
	ui, _ := meta["ui"].(map[string]any)
	v, ok := ui["visibility"]
	if !ok {
		return map[string]bool{"model": true, "app": true}
	}
	out := map[string]bool{}
	switch t := v.(type) {
	case string:
		out[t] = true
	case []any:
		for _, x := range t {
			if s, ok := x.(string); ok {
				out[s] = true
			}
		}
	}
	return out
}

// ModelVisible reports whether a model may see and call the tool: an
// app-only tool is called by its UI alone.
func ModelVisible(tool map[string]any) bool { return ToolVisibility(tool)["model"] }
