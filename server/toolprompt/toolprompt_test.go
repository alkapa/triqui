package toolprompt

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
)

// --- BuildSystemPrompt tests ---

func TestBuildSystemPrompt_singleTool(t *testing.T) {
	type args struct {
		tools []ToolDef
	}
	tests := []struct {
		name        string
		args        args
		assertValue assert.ValueAssertionFunc
	}{
		{
			name: "single tool with params",
			args: args{
				tools: []ToolDef{
					{
						Name:        "get_weather",
						Description: "Get current weather for a location",
						Parameters:  json.RawMessage(`{"type":"object","properties":{"location":{"type":"string"}}}`),
					},
				},
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				s, ok := i.(string)
				if !assert.True(t, ok) {
					return false
				}
				return assert.Contains(t, s, "get_weather") &&
					assert.Contains(t, s, "Get current weather for a location") &&
					assert.Contains(t, s, `"tool_calls"`) &&
					assert.Contains(t, s, `"location"`)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := BuildSystemPrompt(tt.args.tools)
			tt.assertValue(t, got)
		})
	}
}

func TestBuildSystemPrompt_multipleTools(t *testing.T) {
	tools := []ToolDef{
		{
			Name:        "get_weather",
			Description: "Get weather",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"location":{"type":"string"}}}`),
		},
		{
			Name:        "search",
			Description: "Search the web",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"}}}`),
		},
	}

	got := BuildSystemPrompt(tools)

	assert.Contains(t, got, "get_weather")
	assert.Contains(t, got, "search")
	assert.Contains(t, got, "Search the web")
}

func TestBuildSystemPrompt_noParams(t *testing.T) {
	tools := []ToolDef{
		{
			Name:        "get_time",
			Description: "Get current time",
		},
	}

	got := BuildSystemPrompt(tools)

	assert.Contains(t, got, "get_time")
	assert.Contains(t, got, "Get current time")
}

// --- ParseToolCalls tests ---

func TestParseToolCalls_valid(t *testing.T) {
	type args struct {
		text string
	}
	tests := []struct {
		name         string
		args         args
		assertCalls  assert.ValueAssertionFunc
		assertRemain assert.ValueAssertionFunc
		assertError  assert.ErrorAssertionFunc
	}{
		{
			name: "clean JSON",
			args: args{
				text: `{"tool_calls":[{"id":"call_1","name":"get_weather","arguments":{"location":"Paris"}}]}`,
			},
			assertCalls: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				calls, ok := i.([]ToolCall)
				if !assert.True(t, ok) {
					return false
				}
				return assert.Len(t, calls, 1) &&
					assert.Equal(t, "call_1", calls[0].ID) &&
					assert.Equal(t, "get_weather", calls[0].Name) &&
					assert.Contains(t, calls[0].Arguments, "Paris")
			},
			assertRemain: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				return assert.Equal(t, "", i)
			},
			assertError: func(t assert.TestingT, err error, _ ...interface{}) bool {
				return assert.NoError(t, err)
			},
		},
		{
			name: "multiple tool calls",
			args: args{
				text: `{"tool_calls":[{"id":"call_1","name":"get_weather","arguments":{"location":"Paris"}},{"id":"call_2","name":"search","arguments":{"query":"best restaurants"}}]}`,
			},
			assertCalls: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				calls, ok := i.([]ToolCall)
				if !assert.True(t, ok) {
					return false
				}
				return assert.Len(t, calls, 2) &&
					assert.Equal(t, "call_1", calls[0].ID) &&
					assert.Equal(t, "call_2", calls[1].ID)
			},
			assertRemain: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				return assert.Equal(t, "", i)
			},
			assertError: func(t assert.TestingT, err error, _ ...interface{}) bool {
				return assert.NoError(t, err)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls, remaining, err := ParseToolCalls(tt.args.text)
			tt.assertError(t, err)
			tt.assertCalls(t, calls)
			tt.assertRemain(t, remaining)
		})
	}
}

func TestParseToolCalls_noToolCalls(t *testing.T) {
	text := "The weather in Paris is sunny and 18 degrees."
	calls, remaining, err := ParseToolCalls(text)

	assert.NoError(t, err)
	assert.Nil(t, calls)
	assert.Equal(t, text, remaining)
}

func TestParseToolCalls_inCodeFence(t *testing.T) {
	text := "Here are the tool calls:\n```json\n{\"tool_calls\":[{\"id\":\"call_1\",\"name\":\"get_weather\",\"arguments\":{\"location\":\"Paris\"}}]}\n```"
	calls, remaining, err := ParseToolCalls(text)

	assert.NoError(t, err)
	assert.Len(t, calls, 1)
	assert.Equal(t, "call_1", calls[0].ID)
	assert.Equal(t, "get_weather", calls[0].Name)
	// Text outside the JSON block is remaining.
	assert.Contains(t, remaining, "Here are the tool calls:")
}

func TestParseToolCalls_mixedWithText(t *testing.T) {
	text := "Let me call the tool.\n{\"tool_calls\":[{\"id\":\"call_1\",\"name\":\"search\",\"arguments\":{\"query\":\"Go\"}}]}\nDone."
	calls, remaining, err := ParseToolCalls(text)

	assert.NoError(t, err)
	assert.Len(t, calls, 1)
	assert.Equal(t, "search", calls[0].Name)
	assert.Contains(t, remaining, "Let me call the tool.")
}

func TestParseToolCalls_missingID(t *testing.T) {
	text := `{"tool_calls":[{"name":"get_weather","arguments":{"location":"Paris"}}]}`
	calls, _, err := ParseToolCalls(text)

	assert.NoError(t, err)
	assert.Len(t, calls, 1)
	// Should generate an ID when missing.
	assert.NotEmpty(t, calls[0].ID)
	assert.Equal(t, "get_weather", calls[0].Name)
}

func TestParseToolCalls_argumentsAsObject(t *testing.T) {
	text := `{"tool_calls":[{"id":"call_1","name":"get_weather","arguments":{"location":"Paris","units":"celsius"}}]}`
	calls, _, err := ParseToolCalls(text)

	assert.NoError(t, err)
	assert.Len(t, calls, 1)
	// Arguments should be a JSON string.
	var args map[string]interface{}
	assert.NoError(t, json.Unmarshal([]byte(calls[0].Arguments), &args))
	assert.Equal(t, "Paris", args["location"])
	assert.Equal(t, "celsius", args["units"])
}

// --- FormatToolResult tests ---

func TestFormatToolResult(t *testing.T) {
	type args struct {
		callID string
		name   string
		result string
	}
	tests := []struct {
		name        string
		args        args
		assertValue assert.ValueAssertionFunc
	}{
		{
			name: "basic result",
			args: args{
				callID: "call_1",
				name:   "get_weather",
				result: `{"temp": 18, "condition": "cloudy"}`,
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				s, ok := i.(string)
				if !assert.True(t, ok) {
					return false
				}
				return assert.Contains(t, s, "call_1") &&
					assert.Contains(t, s, "get_weather") &&
					assert.Contains(t, s, "cloudy")
			},
		},
		{
			name: "plain text result",
			args: args{
				callID: "call_2",
				name:   "search",
				result: "No results found",
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				s, ok := i.(string)
				if !assert.True(t, ok) {
					return false
				}
				return assert.Contains(t, s, "call_2") &&
					assert.Contains(t, s, "search") &&
					assert.Contains(t, s, "No results found")
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FormatToolResult(tt.args.callID, tt.args.name, tt.args.result)
			tt.assertValue(t, got)
		})
	}
}
