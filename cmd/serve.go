package cmd

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"triqui/config"
	"triqui/registry"
	"triqui/server"
	acpbridge "triqui/server/acp"

	"github.com/spf13/cobra"
)

// NewServeCmd creates the serve command that starts the proxy server.
func NewServeCmd() *cobra.Command {
	var (
		portFlag int
		cliFlag  string
		allFlag  bool
	)

	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Start the OpenAI-compatible proxy server",
		RunE: func(_ *cobra.Command, _ []string) error {
			cfg, err := resolveConfig(portFlag, cliFlag, allFlag)
			if err != nil {
				return err
			}

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			agents := make(map[string]*acpbridge.Agent)
			for _, agentCfg := range cfg.Agents {
				fmt.Printf("Starting agent: %s\n", agentCfg.Name)
				agent, agentErr := acpbridge.NewAgent(ctx, agentCfg.Name, agentCfg.Command)
				if agentErr != nil {
					for _, a := range agents {
						a.Stop()
					}
					return fmt.Errorf("failed to start agent %s: %w", agentCfg.Name, agentErr)
				}
				agents[agentCfg.Name] = agent
			}

			router := acpbridge.NewRouter(agents, cfg)
			handler := server.NewHandler(router)
			srv := &http.Server{
				Addr:              fmt.Sprintf(":%d", cfg.Server.Port),
				Handler:           server.NewServer(handler),
				ReadHeaderTimeout: 10 * time.Second,
			}

			sigCh := make(chan os.Signal, 1)
			signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

			go func() {
				fmt.Printf("Triqui listening on :%d\n", cfg.Server.Port)
				if listenErr := srv.ListenAndServe(); listenErr != http.ErrServerClosed {
					log.Fatalf("server error: %v", listenErr)
				}
			}()

			<-sigCh
			fmt.Println("\nShutting down...")

			shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer shutdownCancel()
			if shutdownErr := srv.Shutdown(shutdownCtx); shutdownErr != nil {
				log.Printf("shutdown error: %v", shutdownErr)
			}

			for _, a := range agents {
				a.Stop()
			}

			fmt.Println("Stopped.")
			return nil
		},
	}

	cmd.Flags().IntVarP(&portFlag, "port", "p", 0, "Server port (default 8080)")
	cmd.Flags().StringVarP(&cliFlag, "cli", "c", "", "CLIs to start (comma-separated)")
	cmd.Flags().BoolVarP(&allFlag, "all", "a", false, "Start all known CLIs")
	return cmd
}

func resolveConfig(port int, cliFlag string, allFlag bool) (*config.Config, error) {
	hasCLIFlags := cliFlag != "" || allFlag

	if hasCLIFlags {
		cfg := buildConfigFromFlags(cliFlag, allFlag)
		if port > 0 {
			cfg.Server.Port = port
		} else if cfg.Server.Port == 0 {
			cfg.Server.Port = 8080
		}
		return cfg, cfg.Validate()
	}

	// Try loading yaml
	if _, err := os.Stat("triqui.yaml"); err == nil {
		cfg, loadErr := config.Load("triqui.yaml")
		if loadErr != nil {
			return nil, loadErr
		}
		if port > 0 {
			cfg.Server.Port = port
		}
		return cfg, nil
	}

	return nil, errors.New("no configuration found. Use 'triqui init --cli <names>' or 'triqui serve -c <names>' or 'triqui serve -a'")
}

func buildConfigFromFlags(cliFlag string, allFlag bool) *config.Config {
	var agents []config.Agent

	var clis []registry.KnownCLI
	if allFlag {
		clis = registry.All()
	} else {
		for _, name := range strings.Split(cliFlag, ",") {
			name = strings.TrimSpace(name)
			if cli, ok := registry.Find(name); ok {
				clis = append(clis, cli)
			}
		}
	}

	for _, cli := range clis {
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

	return &config.Config{
		Server: config.ServerConfig{Port: 8080},
		Agents: agents,
	}
}
