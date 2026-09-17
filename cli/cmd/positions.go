package cmd

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/RyanMoreau/dn/cli/internal/style"
	"github.com/RyanMoreau/dn/cli/internal/venue"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/lipgloss/table"
	"github.com/spf13/cobra"
)

var positionsCmd = &cobra.Command{
	Use:     "positions <address>",
	Aliases: []string{"pos"},
	Short:   "Read any Hyperliquid account's open book (read-only, no keys)",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		out, err := renderPositions(cmd.Context(), args[0])
		if err != nil {
			return err
		}
		fmt.Print(out)
		return nil
	},
}

// renderPositions returns an account's open book as a string, shared by the
// `positions` command and the hub TUI.
func renderPositions(ctx context.Context, address string) (string, error) {
	hl := venue.NewHyperliquid()
	acct, err := hl.Account(ctx, address)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, style.Banner("positions · read-only"))
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, style.KV("Account value", style.AcidS.Render(style.USD(acct.Value, 2))))
	fmt.Fprintln(&b, style.KV("Total notional", style.USD(acct.Notional, 0)))
	fmt.Fprintln(&b, style.KV("Withdrawable", style.USD(acct.Withdrawable, 2)))
	fmt.Fprintln(&b)

	if len(acct.Positions) == 0 {
		fmt.Fprintln(&b, style.Dim.Render("  No open perp positions on this account."))
		fmt.Fprintln(&b)
		return b.String(), nil
	}

	t := table.New().
		Border(lipgloss.NormalBorder()).
		BorderStyle(lipgloss.NewStyle().Foreground(style.Line)).
		BorderRow(false).
		StyleFunc(func(row, col int) lipgloss.Style {
			s := lipgloss.NewStyle().Padding(0, 1)
			if row == table.HeaderRow {
				s = style.Header.Padding(0, 1)
			}
			if col > 1 {
				s = s.Align(lipgloss.Right)
			}
			return s
		}).
		Headers("MARKET", "SIDE", "SIZE", "ENTRY", "NOTIONAL", "uPnL", "LEV")

	for _, p := range acct.Positions {
		side := style.Good.Render("LONG")
		if p.Side() == "short" {
			side = style.Bad.Render("SHORT")
		}
		pnl := style.Sign(p.UnrealizedPnl, style.USD(p.UnrealizedPnl, 0))
		lev := style.Dim.Render("—")
		if p.Leverage > 0 {
			lev = fmt.Sprintf("%.0f×", p.Leverage)
		}
		t.Row(
			style.Cell.Render(p.Coin), side,
			style.Compact(math.Abs(p.Size)),
			style.Price(p.EntryPx),
			style.USD(p.Notional, 0),
			pnl, lev,
		)
	}
	fmt.Fprintln(&b, t)
	fmt.Fprintln(&b, style.Dim.Render(fmt.Sprintf("  %d open positions · read straight from Hyperliquid", len(acct.Positions))))
	fmt.Fprintln(&b)
	return b.String(), nil
}
