// Package main is the entry point for the triqui proxy.
package main

import (
	"fmt"
	"os"

	"triqui/cmd"

	"github.com/spf13/cobra"
)

func main() {
	root := &cobra.Command{
		Use:   "triqui",
		Short: "OpenAI-compatible proxy for ACP agent CLIs",
	}

	root.AddCommand(cmd.NewInitCmd())
	root.AddCommand(cmd.NewServeCmd())

	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
