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

// venues is the cross-venue funding view: one coin's funding rate on Hyperliquid,
// Binance, and Bybit side by side, annualized apples-to-apples despite the venues
// funding on different clocks (HL hourly, the CEXes every 8h). The payoff is the
// cross-venue carry — short the venue paying the most, long the one paying the
// least, stay flat on price, and collect the *difference*. This is the trade the
// single-venue board can't see, and the reason the Venue contract has three
// implementations instead of one.

var venuesCmd = &cobra.Command{
	Use:     "venues <coin>",
	Aliases: []string{"xvenue", "cross"},
	Short:   "One coin's funding across Hyperliquid, Binance, and Bybit — and the cross-venue carry",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		out, err := renderVenues(cmd.Context(), strings.ToUpper(args[0]))
		if err != nil {
			return err
		}
		fmt.Print(out)
		return nil
	},
}

// venueRow is one exchange's read for the coin.
type venueRow struct {
	name  string
	every string // funding cadence, for the honesty note
	mkt   venue.Market
	err   error
}

func renderVenues(ctx context.Context, coin string) (string, error) {
	sources := []struct {
		name  string
		every string
		v     venue.Venue
	}{
		{"Hyperliquid", "1h", venue.NewHyperliquid()},
		{"Binance", "8h", venue.NewBinance()},
		{"Bybit", "8h", venue.NewBybit()},
	}

	rows := make([]venueRow, len(sources))
	done := make(chan int, len(sources))
	for i, s := range sources {
		go func(i int, name, every string, v venue.Venue) {
			m, err := v.Market(ctx, coin)
			rows[i] = venueRow{name: name, every: every, mkt: m, err: err}
			done <- i
		}(i, s.name, s.every, s.v)
	}
	for range sources {
		<-done
	}

	var b strings.Builder
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, style.Banner("cross-venue funding · "+coin))
	fmt.Fprintln(&b)

	t := table.New().
		Border(lipgloss.NormalBorder()).
		BorderStyle(lipgloss.NewStyle().Foreground(style.Line)).
		BorderRow(false).
		StyleFunc(func(row, col int) lipgloss.Style {
			s := lipgloss.NewStyle().Padding(0, 1)
			if row == table.HeaderRow {
				s = style.Header.Padding(0, 1)
			}
			if col > 0 {
				s = s.Align(lipgloss.Right)
			}
			return s
		}).
		Headers("VENUE", "FUNDING/YR", "PAYS", "MARK", "24H VOL", "FUNDS")

	// Collect the venues that actually list the coin, for the carry math.
	var live []venueRow
	for _, r := range rows {
		if r.err != nil {
			t.Row(style.Cell.Render(r.name), style.Dim.Render("—"), style.Dim.Render("—"),
				style.Dim.Render("—"), style.Dim.Render("—"), style.Dim.Render(r.every))
			continue
		}
		live = append(live, r)
		pays := style.Good.Render("shorts")
		if r.mkt.FundingHourly < 0 {
			pays = style.Bad.Render("longs")
		}
		t.Row(
			style.Cell.Render(r.name),
			style.SignedPct(r.mkt.FundingAPR(), 1),
			pays,
			style.Price(r.mkt.Mark),
			"$"+style.Compact(r.mkt.DayVolume),
			style.Dim.Render(r.every),
		)
	}
	fmt.Fprintln(&b, t)
	fmt.Fprintln(&b)

	fmt.Fprint(&b, crossVenueCarry(coin, live))

	fmt.Fprintln(&b)
	fmt.Fprintln(&b, style.Dim.Render("  funding normalized to annualized — venues fund on different clocks (HL hourly, CEXes 8h)."))
	fmt.Fprintln(&b, style.Dim.Render("  a cross-venue pair splits margin across venues: flat on price, but each leg liquidates alone. read-only · not advice"))
	return b.String(), nil
}

// crossVenueCarry finds the widest funding spread across the listed venues and
// lays out the delta-neutral pair that harvests it.
func crossVenueCarry(coin string, live []venueRow) string {
	if len(live) < 2 {
		return style.Dim.Render("  Need at least two venues listing "+coin+" to compute a cross-venue carry.") + "\n"
	}
	slices.SortFunc(live, func(a, b venueRow) int { return cmp.Compare(b.mkt.FundingAPR(), a.mkt.FundingAPR()) })
	hi, lo := live[0], live[len(live)-1]                // most-positive vs least-positive funding
	spread := hi.mkt.FundingAPR() - lo.mkt.FundingAPR() // always >= 0

	var b strings.Builder
	fmt.Fprintln(&b, style.Eyebrow("CROSS-VENUE CARRY"))
	fmt.Fprintln(&b)
	if spread < 1 {
		fmt.Fprintln(&b, "  "+style.Dim.Render(fmt.Sprintf(
			"Funding is within %s/yr across venues — no meaningful spread to harvest right now.",
			style.Pct(spread, 1))))
		return b.String()
	}
	// Short the venue paying shorts the most; long the venue paying shorts the
	// least (or paying longs). Net collected ≈ the funding spread.
	line := fmt.Sprintf("  %s %s   %s %s   %s %s/yr",
		style.Bad.Render("SHORT"), style.Cell.Bold(true).Render(hi.name),
		style.Good.Render("LONG"), style.Cell.Bold(true).Render(lo.name),
		style.Sub.Render("net ≈"), style.AcidS.Render(style.Pct(spread, 1)))
	fmt.Fprintln(&b, line)
	fmt.Fprintln(&b, "  "+style.Dim.Render(fmt.Sprintf(
		"%s pays %s (%s/yr) · %s pays %s (%s/yr) — collect the difference, flat on price.",
		hi.name, sideWord(hi.mkt.FundingHourly), style.Pct(hi.mkt.FundingAPR(), 1),
		lo.name, sideWord(lo.mkt.FundingHourly), style.Pct(lo.mkt.FundingAPR(), 1))))
	return b.String()
}

func sideWord(hourly float64) string {
	if hourly < 0 {
		return "longs"
	}
	return "shorts"
}

func init() {
	rootCmd.AddCommand(venuesCmd)
}
