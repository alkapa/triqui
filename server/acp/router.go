package acp

import (
	"fmt"

	"triqui/config"
)

// Route maps a model ID to the agent and underlying model name.
type Route struct {
	Agent *Agent
	Model string
}

// ModelInfo describes a model exposed by the proxy.
type ModelInfo struct {
	ID      string
	OwnedBy string
}

// Router resolves model IDs to agents.
type Router struct {
	models    map[string]Route
	allModels []ModelInfo
}

// NewRouter builds a Router from agents and config.
func NewRouter(agents map[string]*Agent, cfg *config.Config) *Router {
	models := make(map[string]Route)
	var allModels []ModelInfo

	for _, agentCfg := range cfg.Agents {
		agent := agents[agentCfg.Name]
		for _, m := range agentCfg.Models {
			models[m.ID] = Route{
				Agent: agent,
				Model: m.Model,
			}
			allModels = append(allModels, ModelInfo{
				ID:      m.ID,
				OwnedBy: agentCfg.Name,
			})
		}
	}

	return &Router{
		models:    models,
		allModels: allModels,
	}
}

// Resolve finds the route for a model ID.
func (r *Router) Resolve(modelID string) (Route, error) {
	route, ok := r.models[modelID]
	if !ok {
		return Route{}, fmt.Errorf("model %q not found", modelID)
	}
	return route, nil
}

// AllModels returns all registered models.
func (r *Router) AllModels() []ModelInfo {
	return r.allModels
}
