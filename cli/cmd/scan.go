package cmd

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/RyanMoreau/dn/cli/internal/style"
	"github.com/RyanMoreau/dn/cli/internal/venue"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/lipgloss/table"
	"github.com/spf13/cobra"
)

// scan is the opportunity finder: instead of typing a coin and hoping, it pulls
// every market from Hyperliquid, Binance, and Bybit at once, joins them by coin,
// and ranks by the cross-venue funding spread — the annualized difference between
// the venue paying the most and the one paying the least. The top of the list is
// the fattest delta-neutral carry the three books are offering right now. Both
// legs are volume-filtered so the spread is one you could actually fill.

var (
	scanTop    int
	scanMinVol float64
	scanMaxAPR float64
)

var scanCmd = &cobra.Command{
	Use:     "scan",
	Aliases: []string{"arb", "hunt"},
	Short:   "Rank coins by cross-venue funding spread — the fattest carries across HL, Binance, Bybit",
	RunE: func(cmd *cobra.Command, args []string) error {
		out, err := renderScan(scanTop, scanMinVol, scanMaxAPR)
		if err != nil {
			return err
		}
		fmt.Print(out)
		return nil
	},
}

// leg is one venue's read of a coin.
type leg struct {
	venue string
	apr   float64
	vol   float64
}

// opp is a rankable cross-venue opportunity for one coin.
type opp struct {
	coin   string
	spread float64 // annualized %, hi APR - lo APR
	hi, lo leg     // short the hi, long the lo
	minVol float64 // the thinner of the two legs — your real fill constraint
}

func renderScan(top int, minVol, maxAPR float64) (string, error) {
	sources := []struct {
		name string
		v    venue.Venue
	}{
		{"Hyperliquid", venue.NewHyperliquid()},
		{"Binance", venue.NewBinance()},
		{"Bybit", venue.NewBybit()},
	}

	type fetch struct {
		name string
		ms   []venue.Market
		err  error
	}
	results := make([]fetch, len(sources))
	done := make(chan int, len(sources))
	for i, s := range sources {
		go func(i int, name string, v venue.Venue) {
			ms, err := v.Markets()
			results[i] = fetch{name: name, ms: ms, err: err}
			done <- i
		}(i, s.name, s.v)
	}
	for range sources {
		<-done
	}

	// Join by coin, keeping only legs that clear the volume floor — an illiquid
	// leg makes a headline spread unfillable, so it doesn't count.
	byCoin := map[string][]leg{}
	ok := 0
	var failed []string
	for _, r := range results {
		if r.err != nil {
			failed = append(failed, r.name)
			continue
		}
		ok++
		for _, m := range r.ms {
			apr := m.FundingAPR()
			if m.DayVolume < minVol || m.Coin == "" {
				continue
			}
			// Extreme funding (a new-listing squeeze, a market on fire) is transient
			// and unholdable — it ranks first but isn't an opportunity. Drop legs
			// past the sanity cap so the list surfaces carries you could actually sit in.
			if maxAPR > 0 && math.Abs(apr) > maxAPR {
				continue
			}
			byCoin[m.Coin] = append(byCoin[m.Coin], leg{venue: r.name, apr: apr, vol: m.DayVolume})
		}
	}
	if ok < 2 {
		return "", fmt.Errorf("need at least two venues reachable to scan (failed: %s)", strings.Join(failed, ", "))
	}

	// A coin is an opportunity only if it lists on 2+ venues that both clear the
	// floor; the spread is the widest funding gap among them.
	var opps []opp
	for coin, legs := range byCoin {
		if len(legs) < 2 {
			continue
		}
		sort.Slice(legs, func(i, j int) bool { return legs[i].apr > legs[j].apr })
		hi, lo := legs[0], legs[len(legs)-1]
		opps = append(opps, opp{
			coin:   coin,
			spread: hi.apr - lo.apr,
			hi:     hi,
			lo:     lo,
			minVol: minLegVol(hi.vol, lo.vol),
		})
	}
	sort.Slice(opps, func(i, j int) bool { return opps[i].spread > opps[j].spread })
	if top > 0 && len(opps) > top {
		opps = opps[:top]
	}

	var b strings.Builder
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, style.Banner("cross-venue opportunity scan"))
	cap := "no cap"
	if maxAPR > 0 {
		cap = "|funding| ≤ " + style.Pct(maxAPR, 0) + "/yr"
	}
	fmt.Fprintln(&b, style.Dim.Render(fmt.Sprintf(
		"  %d coins on 2+ venues · both legs ≥ $%s/24h · %s · ranked by annualized funding spread",
		len(opps), style.Compact(minVol), cap)))
	if len(failed) > 0 {
		fmt.Fprintln(&b, style.Dim.Render("  (unreachable: "+strings.Join(failed, ", ")+")"))
	}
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
		Headers("COIN", "SPREAD/YR", "SHORT", "LONG", "FILL ≤")

	for _, o := range opps {
		short := fmt.Sprintf("%s %s", o.hi.venue, style.SignedPct(o.hi.apr, 1))
		long := fmt.Sprintf("%s %s", o.lo.venue, style.SignedPct(o.lo.apr, 1))
		t.Row(
			style.Cell.Bold(true).Render(o.coin),
			style.AcidS.Render(style.Pct(o.spread, 1)),
			short,
			long,
			style.Dim.Render("$"+style.Compact(o.minVol)),
		)
	}
	fmt.Fprintln(&b, t)
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, style.Dim.Render("  SHORT the venue paying the most, LONG the one paying the least — flat on price, collect the spread."))
	fmt.Fprintln(&b, style.Dim.Render("  funding normalized to annualized (HL hourly, CEXes 8h) · split margin per venue · read-only · not advice"))
	fmt.Fprintln(&b, style.Dim.Render("  dn venues <coin>  drills into any row."))
	return b.String(), nil
}

func minLegVol(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func init() {
	scanCmd.Flags().IntVar(&scanTop, "top", 20, "rows to show")
	scanCmd.Flags().Float64Var(&scanMinVol, "min-vol", 10_000_000, "minimum 24h USD volume required on BOTH legs")
	scanCmd.Flags().Float64Var(&scanMaxAPR, "max-apr", 400, "drop legs whose |funding| exceeds this (transient squeezes); 0 disables")
	rootCmd.AddCommand(scanCmd)
}
