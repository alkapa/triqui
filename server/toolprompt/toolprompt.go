// Package toolprompt handles system prompt injection for tool calling.
// It generates structured prompts that instruct the model to respond with
// tool calls in a specific JSON format, and parses responses to extract them.
package toolprompt

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"
)

// ToolDef describes a tool available to the model.
type ToolDef struct {
	Name        string
	Description string
	Parameters  json.RawMessage // JSON Schema, may be nil
}

// ToolCall represents a tool invocation extracted from model output.
type ToolCall struct {
	ID        string
	Name      string
	Arguments string // JSON string
}

// BuildSystemPrompt generates a system prompt section describing available
// tools and the JSON format the model must use to invoke them.
func BuildSystemPrompt(tools []ToolDef) string {
	var b strings.Builder

	b.WriteString("You have access to the following tools. When you decide to call one or more tools, " +
		"you MUST respond ONLY with a JSON object in this exact format, with no other text before or after it:\n\n" +
		`{"tool_calls":[{"id":"call_<unique_id>","name":"<tool_name>","arguments":{<arguments>}}]}` + "\n\n" +
		"Rules:\n" +
		"- Respond ONLY with the JSON object when calling tools, no additional text.\n" +
		"- The \"id\" field must be a unique string starting with \"call_\".\n" +
		"- The \"arguments\" field must be a JSON object matching the tool's parameters.\n" +
		"- You may call multiple tools at once by adding multiple entries to the array.\n" +
		"- If you do NOT need to call any tool, respond normally with plain text.\n\n" +
		"Available tools:\n\n")

	for _, tool := range tools {
		b.WriteString(fmt.Sprintf("### %s\n", tool.Name))
		if tool.Description != "" {
			b.WriteString(fmt.Sprintf("%s\n", tool.Description))
		}
		if len(tool.Parameters) > 0 {
			b.WriteString(fmt.Sprintf("Parameters: %s\n", string(tool.Parameters)))
		}
		b.WriteString("\n")
	}

	return b.String()
}

// toolCallsEnvelope is the JSON structure the model is instructed to produce.
type toolCallsEnvelope struct {
	ToolCalls []rawToolCall `json:"tool_calls"`
}

// rawToolCall is a single tool call as produced by the model.
type rawToolCall struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// jsonBlockRe matches a JSON code fence.
var jsonBlockRe = regexp.MustCompile("(?s)```(?:json)?\\s*\\n?(\\{.*?\\})\\s*\\n?```")

// ParseToolCalls attempts to extract tool calls from agent text output.
// It returns the parsed tool calls and any remaining text outside the JSON block.
// If no tool calls are detected, it returns (nil, originalText, nil).
func ParseToolCalls(text string) ([]ToolCall, string, error) {
	trimmed := strings.TrimSpace(text)

	// Strategy 1: The entire text is the JSON envelope.
	if calls, err := tryParseEnvelope(trimmed); err == nil {
		return calls, "", nil
	}

	// Strategy 2: JSON inside a code fence.
	if matches := jsonBlockRe.FindStringSubmatchIndex(text); matches != nil {
		jsonStr := text[matches[2]:matches[3]]
		if calls, err := tryParseEnvelope(jsonStr); err == nil {
			remaining := strings.TrimSpace(text[:matches[0]] + text[matches[1]:])
			return calls, remaining, nil
		}
	}

	// Strategy 3: Find a JSON object containing "tool_calls" anywhere in the text.
	if start, end, ok := findJSONObject(text, `"tool_calls"`); ok {
		jsonStr := text[start:end]
		if calls, err := tryParseEnvelope(jsonStr); err == nil {
			remaining := strings.TrimSpace(text[:start] + text[end:])
			return calls, remaining, nil
		}
	}

	// No tool calls found.
	return nil, text, nil
}

// tryParseEnvelope parses a JSON string as a tool_calls envelope.
func tryParseEnvelope(s string) ([]ToolCall, error) {
	var env toolCallsEnvelope
	if err := json.Unmarshal([]byte(s), &env); err != nil {
		return nil, err
	}
	if len(env.ToolCalls) == 0 {
		return nil, fmt.Errorf("no tool_calls in envelope")
	}

	calls := make([]ToolCall, len(env.ToolCalls))
	for i, raw := range env.ToolCalls {
		id := raw.ID
		if id == "" {
			id = "call_" + uuid.NewString()
		}

		args := "{}"
		if len(raw.Arguments) > 0 {
			args = string(raw.Arguments)
		}

		calls[i] = ToolCall{
			ID:        id,
			Name:      raw.Name,
			Arguments: args,
		}
	}

	return calls, nil
}

// findJSONObject scans text for a top-level JSON object containing needle.
// Returns the start and end byte offsets and true if found.
func findJSONObject(text, needle string) (int, int, bool) {
	idx := strings.Index(text, needle)
	if idx < 0 {
		return 0, 0, false
	}

	// Walk backwards to find the opening brace.
	start := -1
	for i := idx - 1; i >= 0; i-- {
		if text[i] == '{' {
			start = i
			break
		}
	}
	if start < 0 {
		return 0, 0, false
	}

	// Walk forward from start, counting braces to find the matching close.
	depth := 0
	inString := false
	escape := false
	for i := start; i < len(text); i++ {
		ch := text[i]
		if escape {
			escape = false
			continue
		}
		if ch == '\\' && inString {
			escape = true
			continue
		}
		if ch == '"' {
			inString = !inString
			continue
		}
		if inString {
			continue
		}
		if ch == '{' {
			depth++
		} else if ch == '}' {
			depth--
			if depth == 0 {
				return start, i + 1, true
			}
		}
	}

	return 0, 0, false
}

// FormatToolResult formats a tool execution result for inclusion in a follow-up prompt.
func FormatToolResult(callID, name, result string) string {
	return fmt.Sprintf("[tool_result call_id=%s tool=%s]\n%s\n[/tool_result]", callID, name, result)
}
