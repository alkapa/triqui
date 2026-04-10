package server

import (
	"context"
	"net/http"
)

// Prompter resolves model IDs and sends prompts to agents.
type Prompter interface {
	Resolve(modelID string) (PromptRoute, error)
	Models() []Model
}

// PromptRoute holds the send function and underlying model name for a resolved model.
type PromptRoute interface {
	SendPrompt(ctx context.Context, in *SendPromptRequest) (<-chan SendPromptResponse, error)
}

// ContentKind distinguishes text from image content parts.
type ContentKind int

const (
	// ContentText indicates a plain text content part.
	ContentText ContentKind = iota
	// ContentImage indicates a base64-encoded image content part.
	ContentImage
)

// ContentPart is a single piece of content within a message.
type ContentPart struct {
	Kind     ContentKind
	Text     string // when Kind == ContentText
	ImageB64 string // when Kind == ContentImage
	MimeType string // when Kind == ContentImage
}

// MessagePromptRequest represents a single chat message with multi-part content.
type MessagePromptRequest struct {
	Role    string
	Content []ContentPart
}

// SendPromptRequest holds the messages for a prompt.
type SendPromptRequest struct {
	Messages []MessagePromptRequest
}

// ChunkKind distinguishes the type of response chunk.
type ChunkKind int

const (
	// ChunkText is a text chunk from the agent's response.
	ChunkText ChunkKind = iota
	// ChunkThought is a thought/reasoning chunk from the agent.
	ChunkThought
	// ChunkImage is an image chunk from the agent's response.
	ChunkImage
)

// SendPromptResponse is a single chunk of a prompt response.
type SendPromptResponse struct {
	Kind     ChunkKind
	Text     string // ChunkText and ChunkThought
	ImageB64 string // ChunkImage
	MimeType string // ChunkImage
}

// Model describes a model exposed by the proxy.
type Model struct {
	ID      string
	OwnedBy string
}

// Handler implements the OpenAI-compatible HTTP endpoints.
type Handler struct {
	prompter Prompter
}

// NewHandler creates a Handler from a Prompter.
func NewHandler(prompter Prompter) *Handler {
	return &Handler{prompter: prompter}
}

// Models handles GET /v1/models.
func (h *Handler) Models(_ http.ResponseWriter, _ *http.Request) {
	// TODO: implement
}

// ResponsesRequest is the request body for the /v1/responses endpoint.
type ResponsesRequest struct {
	/* Ejemplo de la estructura del request
	{
	  "metadata": {
	    "additionalProp1": "string",
	    "additionalProp2": "string",
	    "additionalProp3": "string"
	  },
	  "temperature": 1,
	  "top_p": 1,
	  "safety_identifier": "safety-identifier-1234",
	  "prompt_cache_key": "prompt-cache-key-1234",
	  "service_tier": "auto",
	  "prompt_cache_retention": "in-memory",
	  "top_logprobs": 0,
	  "previous_response_id": "string",
	  "model": "gpt-5.1",
	  "reasoning": {
	    "effort": "medium",
	    "summary": "auto",
	    "generate_summary": "auto"
	  },
	  "background": false,
	  "max_output_tokens": 0,
	  "max_tool_calls": 0,
	  "text": {
	    "format": {
	      "type": "text"
	    },
	    "verbosity": "medium"
	  },
	  "tools": [
	    {
	      "type": "function",
	      "name": "string",
	      "description": "string",
	      "parameters": {
	        "additionalProp1": "string",
	        "additionalProp2": "string",
	        "additionalProp3": "string"
	      },
	      "strict": true,
	      "defer_loading": true
	    },
	    {
	      "type": "file_search",
	      "name": "string",
	      "description": "string",
	      "parameters": {
	        "additionalProp1": "string",
	        "additionalProp2": "string",
	        "additionalProp3": "string"
	      },
	      "strict": true,
	      "defer_loading": true,
	      "vector_store_ids": [
	        "string"
	      ],
	      "max_num_results": 0,
	      "ranking_options": {
	        "ranker": "auto",
	        "score_threshold": 0,
	        "hybrid_search": {
	          "embedding_weight": 0,
	          "text_weight": 0
	        }
	      },
	      "filters": {}
	    },
	    {
	      "type": "computer",
	      "name": "string",
	      "description": "string",
	      "parameters": {
	        "additionalProp1": "string",
	        "additionalProp2": "string",
	        "additionalProp3": "string"
	      },
	      "strict": true,
	      "defer_loading": true
	    },
	    {
	      "type": "computer_use_preview",
	      "name": "string",
	      "description": "string",
	      "parameters": {
	        "additionalProp1": "string",
	        "additionalProp2": "string",
	        "additionalProp3": "string"
	      },
	      "strict": true,
	      "defer_loading": true,
	      "environment": "windows",
	      "display_width": 0,
	      "display_height": 0
	    },
	    {
	      "type": "web_search",
	      "name": "string",
	      "description": "string",
	      "parameters": {
	        "additionalProp1": "string",
	        "additionalProp2": "string",
	        "additionalProp3": "string"
	      },
	      "strict": true,
	      "defer_loading": true,
	      "filters": {
	        "allowed_domains": []
	      },
	      "user_location": {
	        "type": "approximate",
	        "country": "string",
	        "region": "string",
	        "city": "string",
	        "timezone": "string"
	      },
	      "search_context_size": "medium"
	    },
	    {
	      "type": "function",
	      "name": "string",
	      "description": "string",
	      "parameters": {
	        "additionalProp1": "string",
	        "additionalProp2": "string",
	        "additionalProp3": "string"
	      },
	      "strict": true,
	      "defer_loading": true,
	      "server_label": "string",
	      "server_url": "string",
	      "connector_id": "connector_dropbox",
	      "authorization": "string",
	      "server_description": "string",
	      "headers": {
	        "additionalProp1": "string",
	        "additionalProp2": "string",
	        "additionalProp3": "string"
	      },
	      "allowed_tools": [],
	      "require_approval": "always"
	    },
	    {
	      "type": "function",
	      "name": "string",
	      "description": "string",
	      "parameters": {
	        "additionalProp1": "string",
	        "additionalProp2": "string",
	        "additionalProp3": "string"
	      },
	      "strict": true,
	      "defer_loading": true,
	      "container": "string"
	    },
	    {
	      "type": "function",
	      "name": "string",
	      "description": "string",
	      "parameters": {
	        "additionalProp1": "string",
	        "additionalProp2": "string",
	        "additionalProp3": "string"
	      },
	      "strict": true,
	      "defer_loading": true,
	      "model": "string",
	      "quality": "auto",
	      "size": "auto",
	      "output_format": "png",
	      "output_compression": 100,
	      "moderation": "auto",
	      "background": "auto",
	      "input_fidelity": "high",
	      "input_image_mask": {
	        "image_url": "string",
	        "file_id": "string",
	        "additionalProp1": {}
	      },
	      "partial_images": 0,
	      "action": "generate"
	    },
	    {
	      "type": "local_shell",
	      "name": "string",
	      "description": "string",
	      "parameters": {
	        "additionalProp1": "string",
	        "additionalProp2": "string",
	        "additionalProp3": "string"
	      },
	      "strict": true,
	      "defer_loading": true
	    },
	    {
	      "type": "shell",
	      "name": "string",
	      "description": "string",
	      "parameters": {
	        "additionalProp1": "string",
	        "additionalProp2": "string",
	        "additionalProp3": "string"
	      },
	      "strict": true,
	      "defer_loading": true,
	      "environment": {}
	    },
	    {
	      "type": "custom",
	      "name": "string",
	      "description": "string",
	      "parameters": {
	        "additionalProp1": "string",
	        "additionalProp2": "string",
	        "additionalProp3": "string"
	      },
	      "strict": true,
	      "defer_loading": true,
	      "format": {
	        "type": "text"
	      }
	    },
	    {
	      "type": "namespace",
	      "name": "string",
	      "description": "string",
	      "parameters": {
	        "additionalProp1": "string",
	        "additionalProp2": "string",
	        "additionalProp3": "string"
	      },
	      "strict": true,
	      "defer_loading": true,
	      "tools": [
	        {
	          "name": "AWb33PoratS1d-8VqanEgKQelrgXRMcCdUvTqdI0rEB8IcsazZu6tV-ktQqINyC5qimgzVJzACrpndFdBxVsEnkoYd",
	          "description": "string",
	          "parameters": {},
	          "strict": true,
	          "type": "function",
	          "defer_loading": true
	        },
	        {
	          "name": "-hWIKWRQQ958W_NjBNWDUZgficaNrkT_bT_RNA54NRVSrosAHAr_",
	          "description": "string",
	          "parameters": {},
	          "strict": true,
	          "type": "custom",
	          "defer_loading": true,
	          "format": {
	            "type": "text"
	          }
	        }
	      ]
	    },
	    {
	      "type": "tool_search",
	      "name": "string",
	      "description": "string",
	      "parameters": {},
	      "strict": true,
	      "defer_loading": true,
	      "execution": "server"
	    },
	    {
	      "type": "web_search_preview",
	      "name": "string",
	      "description": "string",
	      "parameters": {
	        "additionalProp1": "string",
	        "additionalProp2": "string",
	        "additionalProp3": "string"
	      },
	      "strict": true,
	      "defer_loading": true,
	      "user_location": {
	        "type": "approximate",
	        "country": "string",
	        "region": "string",
	        "city": "string",
	        "timezone": "string"
	      },
	      "search_context_size": "low",
	      "search_content_types": [
	        "text"
	      ]
	    },
	    {
	      "type": "apply_patch",
	      "name": "string",
	      "description": "string",
	      "parameters": {
	        "additionalProp1": "string",
	        "additionalProp2": "string",
	        "additionalProp3": "string"
	      },
	      "strict": true,
	      "defer_loading": true
	    }
	  ],
	  "tool_choice": "none",
	  "prompt": {
	    "id": "string",
	    "version": "string",
	    "variables": {
	      "additionalProp1": "string",
	      "additionalProp2": "string",
	      "additionalProp3": "string"
	    }
	  },
	  "truncation": "disabled",
	  "input": "string",
	  "include": [
	    "file_search_call.results"
	  ],
	  "parallel_tool_calls": true,
	  "store": true,
	  "instructions": "string",
	  "stream": false,
	  "stream_options": null,
	  "conversation": null,
	  "context_management": [
	    {
	      "type": "string",
	      "compact_threshold": 0
	    }
	  ]
	}
	*/
	Model  string
	Stream bool
}

// Responses handles POST /v1/responses.
func (h *Handler) Responses(w http.ResponseWriter, r *http.Request) {
	// TODO: implement
	var req ResponsesRequest
	// Si es Stream -> ResponsesWriteStream
	pr, err := h.prompter.Resolve(req.Model)
	if err != nil {
		// agregar manejo de errores
		return
	}

	resCh, err := pr.SendPrompt(r.Context(),
		&SendPromptRequest{
			Messages: []MessagePromptRequest{},
		},
	)
	if err != nil {
		// agregar manejo de errores
		return
	}

	switch req.Stream {
	case true:
		h.ResponsesWriteStream(w, resCh)
	case false:
		h.ResponsesWriteNonStream(w, resCh)
	}
}

// ResponsesWriteNonStream writes a complete JSON response after all chunks are received.
func (h *Handler) ResponsesWriteNonStream(_ http.ResponseWriter, _ <-chan SendPromptResponse) {
	// TODO: implement
}

// ResponsesWriteStream writes SSE events as chunks arrive.
func (h *Handler) ResponsesWriteStream(_ http.ResponseWriter, _ <-chan SendPromptResponse) {
	// TODO: implement
}
