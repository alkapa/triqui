package acp

import (
	"context"
	"fmt"
	"log/slog"

	acpsdk "github.com/coder/acp-go-sdk"

	"triqui/config"
	"triqui/server"
)

type (
	// ModelID is a unique identifier for a model (e.g. "claude/sonnet").
	ModelID string
	// ModelAgentMapper maps model IDs to their backing agents.
	ModelAgentMapper map[ModelID]*Agent
	// AgentName is the name of an agent CLI (e.g. "claude").
	AgentName string
	// AgentNameMapper maps agent names to their Agent instances.
	AgentNameMapper map[AgentName]*Agent
	// Models is a slice of Model descriptors.
	Models []Model
	// Router dispatches prompt requests to the correct agent based on model ID.
	Router struct {
		modelRouter ModelAgentMapper
		models      Models
	}
	// Model describes a model registered with the router.
	Model struct {
		ID      string
		Model   string
		OwnedBy string
	}
	// PromptRoute holds a resolved agent and model for sending prompts.
	PromptRoute struct {
		model string
		agent *Agent
	}
)

// GetModel returns the underlying model name for a given model ID.
func (m Models) GetModel(modelID string) string {
	for _, m := range m {
		if m.ID == modelID {
			return m.Model
		}
	}
	return ""
}

// GetAgent returns the agent responsible for the given model ID.
func (r ModelAgentMapper) GetAgent(modelID string) (*Agent, error) {
	agent, ok := r[ModelID(modelID)]
	if !ok {
		return nil, fmt.Errorf("no agent router for %s", modelID)
	}

	return agent, nil
}

// Set registers an agent for a model ID.
func (r ModelAgentMapper) Set(modelID string, router *Agent) {
	r[ModelID(modelID)] = router
}

// NewModelAgentRouter builds a ModelAgentMapper from the config's agent-model associations.
func (a AgentNameMapper) NewModelAgentRouter(cfg *config.Config) ModelAgentMapper {
	modelRouter := make(ModelAgentMapper)

	for _, agent := range cfg.Agents {
		router := a[AgentName(agent.Name)]
		for _, model := range agent.Models {
			modelRouter.Set(model.ID, router)
		}
	}

	return modelRouter
}

// Set registers an agent by name.
func (a AgentNameMapper) Set(name string, agent *Agent) {
	a[AgentName(name)] = agent
}

// NewRouter builds a Router from agents and config.
func NewRouter(agents AgentNameMapper, cfg *config.Config) *Router {
	models := make(Models, 0)
	for _, agent := range cfg.Agents {
		for _, model := range agent.Models {
			models = append(
				models,
				Model{
					ID:      model.ID,
					Model:   model.Model,
					OwnedBy: agent.Name,
				},
			)
		}
	}

	return &Router{
		modelRouter: agents.NewModelAgentRouter(cfg),
		models:      models,
	}
}

// Resolve finds the route for a model ID and returns a PromptRoute.
func (r *Router) Resolve(modelID string) (server.PromptRoute, error) {
	agent, err := r.modelRouter.GetAgent(modelID)
	if err != nil {
		slog.Warn("model not found", "err", err)
		return nil, err
	}
	slog.Debug("model resolved", "id", modelID, "agent", agent.name)

	return &PromptRoute{
		model: r.models.GetModel(modelID),
		agent: agent,
	}, nil
}

// Models returns all registered models.
func (r *Router) Models() []server.Model {
	models := make([]server.Model, len(r.models))
	for i, model := range r.models {
		models[i] = server.Model{
			ID:      model.ID,
			OwnedBy: model.OwnedBy,
		}
	}
	return models
}

// SendPrompt translates ContentParts to ACP ContentBlocks and forwards the prompt to the agent.
func (p *PromptRoute) SendPrompt(ctx context.Context, in *server.SendPromptRequest) (<-chan server.SendPromptResponse, error) {
	var blocks []acpsdk.ContentBlock
	for _, msg := range in.Messages {
		for _, part := range msg.Content {
			switch part.Kind {
			case server.ContentText:
				blocks = append(blocks, acpsdk.TextBlock(fmt.Sprintf("[%s] %s", msg.Role, part.Text)))
			case server.ContentImage:
				blocks = append(blocks, acpsdk.ImageBlock(part.ImageB64, part.MimeType))
			}
		}
	}

	chunkCh, err := p.agent.SendPrompt(ctx, p.model, in.SessionKey, blocks)
	if err != nil {
		return nil, err
	}

	out := make(chan server.SendPromptResponse)

	go func() {
		defer close(out)
		for chunk := range chunkCh {
			var resp server.SendPromptResponse
			switch chunk.Kind {
			case ChunkText:
				resp = server.SendPromptResponse{Kind: server.ChunkText, Text: chunk.Text}
			case ChunkThought:
				resp = server.SendPromptResponse{Kind: server.ChunkThought, Text: chunk.Text}
			case ChunkImage:
				resp = server.SendPromptResponse{Kind: server.ChunkImage, ImageB64: chunk.ImageB64, MimeType: chunk.MimeType}
			}
			out <- resp
		}
	}()

	return out, nil
}
