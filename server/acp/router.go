package acp

import (
	"context"
	"fmt"
	"log/slog"

	"triqui/config"
	"triqui/server"
)

type route struct {
	agent *Agent
	model string
}

// Router resolves model IDs to agents and implements server.Prompter.
type Router struct {
	models    map[string]route
	allModels []server.ModelInfo
}

// NewRouter builds a Router from agents and config.
func NewRouter(agents map[string]*Agent, cfg *config.Config) *Router {
	models := make(map[string]route)
	var allModels []server.ModelInfo

	for _, agentCfg := range cfg.Agents {
		agent := agents[agentCfg.Name]
		for _, m := range agentCfg.Models {
			models[m.ID] = route{
				agent: agent,
				model: m.Model,
			}
			allModels = append(allModels, server.ModelInfo{
				ID:      m.ID,
				OwnedBy: agentCfg.Name,
			})
		}
	}

	slog.Info("router initialized", "models", len(allModels))
	return &Router{
		models:    models,
		allModels: allModels,
	}
}

// Resolve finds the route for a model ID and returns a PromptRoute.
func (r *Router) Resolve(modelID string) (server.PromptRoute, error) {
	rt, ok := r.models[modelID]
	if !ok {
		slog.Warn("model not found", "model_id", modelID)
		return server.PromptRoute{}, fmt.Errorf("model %q not found", modelID)
	}
	slog.Debug("model resolved", "model_id", modelID, "agent", rt.agent.name, "model", rt.model)
	return server.PromptRoute{
		Model: rt.model,
		SendPrompt: func(ctx context.Context, model string, messages []server.Message) (<-chan string, error) {
			acpMsgs := make([]Message, len(messages))
			for i, m := range messages {
				acpMsgs[i] = Message{Role: m.Role, Content: m.Content}
			}
			return rt.agent.SendPrompt(ctx, model, acpMsgs)
		},
	}, nil
}

// AllModels returns all registered models.
func (r *Router) AllModels() []server.ModelInfo {
	return r.allModels
}
