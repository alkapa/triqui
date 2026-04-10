package server

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestContentPart_text(t *testing.T) {
	tests := []struct {
		name        string
		part        ContentPart
		assertValue assert.ValueAssertionFunc
	}{
		{
			name: "text content part",
			part: ContentPart{
				Kind: ContentText,
				Text: "hello world",
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				p := i.(ContentPart)
				return assert.Equal(t, ContentText, p.Kind) &&
					assert.Equal(t, "hello world", p.Text)
			},
		},
		{
			name: "image content part",
			part: ContentPart{
				Kind:     ContentImage,
				ImageB64: "aWRhdGE=",
				MimeType: "image/png",
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				p := i.(ContentPart)
				return assert.Equal(t, ContentImage, p.Kind) &&
					assert.Equal(t, "aWRhdGE=", p.ImageB64) &&
					assert.Equal(t, "image/png", p.MimeType)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.assertValue(t, tt.part)
		})
	}
}

func TestMessagePromptRequest_multiPartContent(t *testing.T) {
	tests := []struct {
		name        string
		msg         MessagePromptRequest
		assertValue assert.ValueAssertionFunc
	}{
		{
			name: "message with text and image parts",
			msg: MessagePromptRequest{
				Role: "user",
				Content: []ContentPart{
					{Kind: ContentText, Text: "describe this image"},
					{Kind: ContentImage, ImageB64: "base64data", MimeType: "image/jpeg"},
				},
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				m := i.(MessagePromptRequest)
				return assert.Equal(t, "user", m.Role) &&
					assert.Len(t, m.Content, 2) &&
					assert.Equal(t, ContentText, m.Content[0].Kind) &&
					assert.Equal(t, ContentImage, m.Content[1].Kind)
			},
		},
		{
			name: "message with empty content",
			msg: MessagePromptRequest{
				Role:    "assistant",
				Content: []ContentPart{},
			},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				m := i.(MessagePromptRequest)
				return assert.Equal(t, "assistant", m.Role) &&
					assert.Empty(t, m.Content)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.assertValue(t, tt.msg)
		})
	}
}

func TestSendPromptResponse_chunkKinds(t *testing.T) {
	tests := []struct {
		name        string
		resp        SendPromptResponse
		assertValue assert.ValueAssertionFunc
	}{
		{
			name: "text chunk",
			resp: SendPromptResponse{Kind: ChunkText, Text: "hello"},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				r := i.(SendPromptResponse)
				return assert.Equal(t, ChunkText, r.Kind) &&
					assert.Equal(t, "hello", r.Text)
			},
		},
		{
			name: "thought chunk",
			resp: SendPromptResponse{Kind: ChunkThought, Text: "thinking..."},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				r := i.(SendPromptResponse)
				return assert.Equal(t, ChunkThought, r.Kind) &&
					assert.Equal(t, "thinking...", r.Text)
			},
		},
		{
			name: "image chunk",
			resp: SendPromptResponse{Kind: ChunkImage, ImageB64: "imgdata", MimeType: "image/png"},
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				r := i.(SendPromptResponse)
				return assert.Equal(t, ChunkImage, r.Kind) &&
					assert.Equal(t, "imgdata", r.ImageB64) &&
					assert.Equal(t, "image/png", r.MimeType)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.assertValue(t, tt.resp)
		})
	}
}

func TestChunkKind_values(t *testing.T) {
	tests := []struct {
		name        string
		kind        ChunkKind
		assertValue assert.ValueAssertionFunc
	}{
		{
			name: "ChunkText is zero value",
			kind: ChunkText,
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				return assert.Equal(t, ChunkKind(0), i)
			},
		},
		{
			name: "ChunkThought follows ChunkText",
			kind: ChunkThought,
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				return assert.Equal(t, ChunkKind(1), i)
			},
		},
		{
			name: "ChunkImage follows ChunkThought",
			kind: ChunkImage,
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				return assert.Equal(t, ChunkKind(2), i)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.assertValue(t, tt.kind)
		})
	}
}

func TestContentKind_values(t *testing.T) {
	tests := []struct {
		name        string
		kind        ContentKind
		assertValue assert.ValueAssertionFunc
	}{
		{
			name: "ContentText is zero value",
			kind: ContentText,
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				return assert.Equal(t, ContentKind(0), i)
			},
		},
		{
			name: "ContentImage follows ContentText",
			kind: ContentImage,
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				return assert.Equal(t, ContentKind(1), i)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.assertValue(t, tt.kind)
		})
	}
}

func TestNewHandler_setsPrompter(t *testing.T) {
	tests := []struct {
		name        string
		assertValue assert.ValueAssertionFunc
	}{
		{
			name: "handler stores prompter",
			assertValue: func(t assert.TestingT, i interface{}, _ ...interface{}) bool {
				h := i.(*Handler)
				return assert.NotNil(t, h.prompter)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := NewHandler(stubPrompter{})
			tt.assertValue(t, h)
		})
	}
}

// stubPrompter is a minimal Prompter implementation for testing.
type stubPrompter struct{}

func (s stubPrompter) Resolve(_ string) (PromptRoute, error) { return nil, nil }
func (s stubPrompter) Models() []Model                       { return nil }
