// Package cmd provides the CLI commands for triqui.
package cmd

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"triqui/config"
	"triqui/registry"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

// NewInitCmd creates the init command that generates triqui.yaml.
func NewInitCmd() *cobra.Command {
	var cliFlag string

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Generate triqui.yaml configuration file",
		RunE: func(_ *cobra.Command, _ []string) error {
			if cliFlag == "" {
				return fmt.Errorf("--cli is required. Available: %s", strings.Join(registry.Names(), ", "))
			}

			if _, err := os.Stat("triqui.yaml"); err == nil {
				return errors.New("triqui.yaml already exists. Remove it first to reinitialize")
			}

			names := strings.Split(cliFlag, ",")
			var agents []config.Agent
			for _, name := range names {
				name = strings.TrimSpace(name)
				cli, ok := registry.Find(name)
				if !ok {
					return fmt.Errorf("unknown CLI %q. Available: %s", name, strings.Join(registry.Names(), ", "))
				}
				var models []config.Model
				for _, m := range cli.Models {
					models = append(models, config.Model{ID: m.ID, Model: m.Model})
				}
				agents = append(agents, config.Agent{
					Name:    cli.Name,
					Command: cli.Command,
					Models:  models,
				})
			}

			cfg := config.Config{
				Server: config.ServerConfig{Port: 8080},
				Agents: agents,
			}

			data, err := yaml.Marshal(cfg)
			if err != nil {
				return fmt.Errorf("marshaling config: %w", err)
			}
			if writeErr := os.WriteFile("triqui.yaml", data, 0o600); writeErr != nil {
				return fmt.Errorf("writing triqui.yaml: %w", writeErr)
			}

			slog.Info("config file written",
				"path", "triqui.yaml",
				"agents", strings.Join(names, ", "),
			)
			fmt.Println("Done! Edit triqui.yaml to customize model IDs.")
			return nil
		},
	}

	cmd.Flags().StringVar(&cliFlag, "cli", "", "CLIs to configure (comma-separated)")
	return cmd
}
