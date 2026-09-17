package cmd

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/RyanMoreau/dn/cli/internal/style"
	"github.com/RyanMoreau/dn/cli/internal/venue"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/lipgloss/table"
	"github.com/spf13/cobra"
)

var (
	boardTop    int
	boardMinVol float64
)

var boardCmd = &cobra.Command{
	Use:   "board",
	Short: "Live funding board — every market ranked by annualized funding",
	RunE: func(cmd *cobra.Command, args []string) error {
		out, err := renderBoard(cmd.Context(), boardTop, boardMinVol)
		if err != nil {
			return err
		}
		fmt.Print(out)
		return nil
	},
}

// renderBoard fetches markets and returns the funding board as a string, shared
// by the `board` command and the hub TUI.
func renderBoard(ctx context.Context, top int, minVol float64) (string, error) {
	hl := venue.NewHyperliquid()
	ms, err := hl.Markets(ctx)
	if err != nil {
		return "", err
	}
	if minVol > 0 {
		filtered := ms[:0]
		for _, m := range ms {
			if m.DayVolume >= minVol {
				filtered = append(filtered, m)
			}
		}
		ms = filtered
	}
	slices.SortFunc(ms, func(a, b venue.Market) int { return cmp.Compare(b.FundingAPR(), a.FundingAPR()) })
	total := len(ms)
	if top > 0 && len(ms) > top {
		ms = ms[:top]
	}

	t := table.New().
		Border(lipgloss.NormalBorder()).
		BorderStyle(lipgloss.NewStyle().Foreground(style.Line)).
		BorderRow(false).
		StyleFunc(func(row, col int) lipgloss.Style {
			if row == table.HeaderRow {
				s := style.Header.Padding(0, 1)
				if col > 0 {
					s = s.Align(lipgloss.Right)
				}
				return s
			}
			s := lipgloss.NewStyle().Padding(0, 1)
			if col > 0 {
				s = s.Align(lipgloss.Right)
			}
			return s
		}).
		Headers("MARKET", "PRICE", "FUNDING/YR", "PAYS", "LIQUIDITY", "24H VOL")

	for _, m := range ms {
		pays := style.Good.Render("shorts")
		if m.FundingHourly < 0 {
			pays = style.Bad.Render("longs")
		}
		t.Row(
			style.Cell.Render(m.Coin),
			style.Price(m.Mark),
			style.SignedPct(m.FundingAPR(), 1),
			pays,
			"$"+style.Compact(m.OpenInterest),
			"$"+style.Compact(m.DayVolume),
		)
	}

	var b strings.Builder
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, style.Banner("funding board · Hyperliquid"))
	fmt.Fprintln(&b, t)
	fmt.Fprintln(&b, style.Dim.Render(fmt.Sprintf("  %d markets · positive funding pays shorts · not financial advice", total)))
	fmt.Fprintln(&b)
	return b.String(), nil
}

func init() {
	boardCmd.Flags().IntVar(&boardTop, "top", 25, "show only the top N by funding (0 = all)")
	boardCmd.Flags().Float64Var(&boardMinVol, "min-vol", 0, "hide markets under this 24h USD volume")
}
