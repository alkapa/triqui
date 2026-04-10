// Package config loads and validates triqui.yaml configuration.
package config

import (
	"errors"
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// Config is the top-level configuration for the triqui proxy.
type Config struct {
	Server ServerConfig `yaml:"server"`
	Agents []Agent      `yaml:"agents"`
}

// ServerConfig holds HTTP server settings.
type ServerConfig struct {
	Port int `yaml:"port"`
}

// Agent describes a single ACP CLI to proxy requests to.
type Agent struct {
	Name    string  `yaml:"name"`
	Command string  `yaml:"command"`
	Models  []Model `yaml:"models"`
}

// Model maps a public model ID to the underlying CLI model name.
type Model struct {
	ID    string `yaml:"id"`
	Model string `yaml:"model"`
}

// Load reads and validates a triqui.yaml configuration file.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config: %w", err)
	}
	var cfg Config
	if unmarshalErr := yaml.Unmarshal(data, &cfg); unmarshalErr != nil {
		return nil, fmt.Errorf("parsing config: %w", unmarshalErr)
	}
	if validateErr := cfg.Validate(); validateErr != nil {
		return nil, validateErr
	}
	return &cfg, nil
}

// Validate checks that the config is well-formed.
func (c *Config) Validate() error {
	if len(c.Agents) == 0 {
		return errors.New("at least one agent must be configured")
	}
	seen := make(map[string]string) // model id → agent name
	for _, agent := range c.Agents {
		if agent.Name == "" {
			return errors.New("agent name is required")
		}
		if agent.Command == "" {
			return fmt.Errorf("agent %q: command is required", agent.Name)
		}
		if len(agent.Models) == 0 {
			return fmt.Errorf("agent %q: at least one model is required", agent.Name)
		}
		for _, model := range agent.Models {
			if model.ID == "" {
				return fmt.Errorf("agent %q: model id is required", agent.Name)
			}
			if model.Model == "" {
				return fmt.Errorf("agent %q: model %q: model name is required", agent.Name, model.ID)
			}
			if owner, exists := seen[model.ID]; exists {
				return fmt.Errorf("duplicate model id %q (in agents %q and %q)", model.ID, owner, agent.Name)
			}
			seen[model.ID] = agent.Name
		}
	}
	return nil
}
