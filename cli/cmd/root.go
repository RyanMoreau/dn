// Package cmd wires the dn CLI — Monnbot, revived as a Go funding terminal
// and (dry-run) harvester over the venue adapter.
package cmd

import (
	"github.com/RyanMoreau/dn/cli/internal/style"
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:           "dn",
	Short:         "Monnbot — delta-neutral funding terminal & harvester for Hyperliquid",
	Long:          style.Banner("delta-neutral funding terminal · Hyperliquid") + "\n\nRead funding, walk books, and plan delta-neutral carry — all through one venue adapter.",
	SilenceUsage:  true,
	SilenceErrors: false,
}

// Execute runs the root command.
func Execute() error { return rootCmd.Execute() }

func init() {
	rootCmd.AddCommand(boardCmd, spreadCmd, positionsCmd, sizeCmd, harvestCmd, watchCmd, feedCmd)
}
