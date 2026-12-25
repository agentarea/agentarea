package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	modelsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/models/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/service"
)

type chatRequest struct {
	call                 service.AppCall
	stream, includeUsage bool
}

type chatBody struct {
	Model               string        `json:"model"`
	Messages            []chatMessage `json:"messages"`
	Tools               []chatTool    `json:"tools"`
	Temperature         *float64      `json:"temperature"`
	MaxTokens           *int          `json:"max_tokens"`
	MaxCompletionTokens *int          `json:"max_completion_tokens"`
	ReasoningEffort     string        `json:"reasoning_effort"`
	PromptCacheKey      string        `json:"prompt_cache_key"`
	Stream              bool          `json:"stream"`
	StreamOptions       struct {
		IncludeUsage bool `json:"include_usage"`
	} `json:"stream_options"`
	ResponseFormat *struct {
		Type       string `json:"type"`
		JSONSchema struct {
			Schema map[string]any `json:"schema"`
			Strict bool           `json:"strict"`
		} `json:"json_schema"`
	} `json:"response_format"`
}

type chatMessage struct {
	Role       string          `json:"role"`
	Content    json.RawMessage `json:"content"`
	Name       string          `json:"name"`
	ToolCallID string          `json:"tool_call_id"`
	ToolCalls  []struct {
		ID       string `json:"id"`
		Function struct {
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
		} `json:"function"`
	} `json:"tool_calls"`
}

type chatPart struct {
	Type     string `json:"type"`
	Text     string `json:"text"`
	ImageURL struct {
		URL    string `json:"url"`
		Detail string `json:"detail"`
	} `json:"image_url"`
	File struct {
		Filename string `json:"filename"`
		FileData string `json:"file_data"`
	} `json:"file"`
}

type chatTool struct {
	Type     string `json:"type"`
	Function struct {
		Name        string         `json:"name"`
		Description string         `json:"description"`
		Parameters  map[string]any `json:"parameters"`
		Strict      bool           `json:"strict"`
	} `json:"function"`
}

// takenParams are the parameters chatBody reads, and those that change nothing
// in the answer.
func takenParams() map[string]bool {
	out := map[string]bool{}
	for _, k := range []string{
		"model", "messages", "tools", "temperature", "max_tokens", "max_completion_tokens", "reasoning_effort",
		"prompt_cache_key", "stream", "stream_options", "response_format",
		"user", "metadata", "store", "service_tier", "safety_identifier",
	} {
		out[k] = true
	}
	return out
}

// defaultOnly are the parameters taken at OpenAI's default alone.
func defaultOnly() map[string]string {
	return map[string]string{"n": "1", "top_p": "1", "frequency_penalty": "0", "presence_penalty": "0", "logprobs": "false",
		"parallel_tool_calls": "true", "tool_choice": `"auto"`, "stop": "[]"}
}

func badChat(format string, args ...any) error {
	return httpx.BadRequest(fmt.Sprintf(format, args...))
}

// parseChat reads an OpenAI chat request. A parameter that would change the
// answer and is not carried to the model is refused, never dropped.
func parseChat(raw []byte) (chatRequest, error) {
	var given map[string]json.RawMessage
	if err := json.Unmarshal(raw, &given); err != nil {
		return chatRequest{}, badChat("the body is not a JSON object")
	}
	taken, defaults := takenParams(), defaultOnly()
	var refused []string
	for k, v := range given {
		v = bytes.TrimSpace(v)
		if taken[k] || string(v) == "null" {
			continue
		}
		if d, ok := defaults[k]; !ok || strings.TrimSuffix(string(v), ".0") != d {
			refused = append(refused, k)
		}
	}
	if len(refused) > 0 {
		sort.Strings(refused)
		return chatRequest{}, httpx.NewError(http.StatusBadRequest, "unsupported_parameter", "not supported here: "+strings.Join(refused, ", "))
	}
	var b chatBody
	if err := json.Unmarshal(raw, &b); err != nil {
		return chatRequest{}, badChat("%s", err.Error())
	}
	if b.Model == "" {
		return chatRequest{}, badChat("model is required")
	}
	if len(b.Messages) == 0 {
		return chatRequest{}, badChat("messages is required")
	}
	out := chatRequest{stream: b.Stream, includeUsage: b.StreamOptions.IncludeUsage, call: service.AppCall{
		Model: b.Model, Temperature: b.Temperature, MaxTokens: b.MaxCompletionTokens, ReasoningEffort: b.ReasoningEffort, CacheKey: b.PromptCacheKey,
	}}
	if out.call.MaxTokens == nil {
		out.call.MaxTokens = b.MaxTokens
	}
	if out.call.MaxTokens != nil && *out.call.MaxTokens <= 0 {
		return chatRequest{}, badChat("max_tokens must be a positive integer")
	}
	for i, m := range b.Messages {
		msg, err := m.message(i)
		if err != nil {
			return chatRequest{}, err
		}
		out.call.Messages = append(out.call.Messages, msg)
	}
	for i, t := range b.Tools {
		if t.Type != "function" || t.Function.Name == "" {
			return chatRequest{}, badChat("tools[%d]: only named function tools are supported", i)
		}
		out.call.Tools = append(out.call.Tools, modelsapi.ToolDefinition{Name: t.Function.Name, Description: t.Function.Description, Parameters: t.Function.Parameters, Strict: t.Function.Strict})
	}
	if f := b.ResponseFormat; f != nil && f.Type != "text" {
		if f.Type != "json_schema" || f.JSONSchema.Schema == nil {
			return chatRequest{}, badChat("response_format must be text or json_schema with a schema")
		}
		out.call.ResponseSchema, out.call.ResponseStrict = f.JSONSchema.Schema, f.JSONSchema.Strict
	}
	return out, nil
}

func (m chatMessage) message(i int) (modelsapi.Message, error) {
	out := modelsapi.Message{Role: m.Role, Name: m.Name, ToolCallID: m.ToolCallID}
	switch m.Role {
	case "developer":
		out.Role = "system"
	case "system", "user", "assistant":
	case "tool":
		if m.ToolCallID == "" {
			return out, badChat("messages[%d]: a tool message needs tool_call_id", i)
		}
	default:
		return out, badChat("messages[%d]: unknown role %q", i, m.Role)
	}
	for _, c := range m.ToolCalls {
		out.ToolCalls = append(out.ToolCalls, modelsapi.ToolCall{ID: c.ID, Name: c.Function.Name, Arguments: c.Function.Arguments})
	}
	content := bytes.TrimSpace(m.Content)
	if len(content) == 0 || string(content) == "null" {
		if len(out.ToolCalls) == 0 {
			return out, badChat("messages[%d]: content is required", i)
		}
		return out, nil
	}
	if content[0] == '"' {
		err := json.Unmarshal(content, &out.Content)
		return out, err
	}
	var parts []chatPart
	if err := json.Unmarshal(content, &parts); err != nil {
		return out, badChat("messages[%d]: content must be a string or a list of parts", i)
	}
	out.Parts = make([]modelsapi.ContentPart, 0, len(parts))
	for j, p := range parts {
		switch {
		case p.Type == "text":
			out.Parts = append(out.Parts, modelsapi.ContentPart{Type: "text", Text: p.Text})
		case p.Type == "image_url" && p.ImageURL.URL != "" && (p.ImageURL.Detail == "" || p.ImageURL.Detail == "auto"):
			out.Parts = append(out.Parts, modelsapi.ContentPart{Type: "image_url", ImageURL: p.ImageURL.URL})
		case p.Type == "file" && strings.HasPrefix(p.File.FileData, "data:"):
			out.Parts = append(out.Parts, modelsapi.ContentPart{Type: "file", FileData: p.File.FileData, Filename: p.File.Filename})
		default:
			return out, badChat("messages[%d].content[%d]: supported are text, image_url with a url at detail auto, and file with file_data as a data URL", i, j)
		}
	}
	return out, nil
}
