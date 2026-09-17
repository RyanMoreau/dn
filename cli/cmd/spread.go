package cmd

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/RyanMoreau/dn/cli/internal/basis"
	"github.com/RyanMoreau/dn/cli/internal/style"
	"github.com/RyanMoreau/dn/cli/internal/venue"
	"github.com/spf13/cobra"
)

var spreadSize float64

func bookSide(perpSide string) string {
	if perpSide == "long" {
		return "buy"
	}
	return "sell"
}

var spreadCmd = &cobra.Command{
	Use:   "spread <coin>",
	Short: "Funding, trend, and the delta-neutral carry setup for one coin",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		out, err := renderSpread(cmd.Context(), strings.ToUpper(args[0]), spreadSize)
		if err != nil {
			return err
		}
		fmt.Print(out)
		return nil
	},
}

// renderSpread returns the one-coin carry setup as a string, shared by the
// `spread` command and the hub TUI.
func renderSpread(ctx context.Context, coin string, size float64) (string, error) {
	hl := venue.NewHyperliquid()
	m, err := hl.Market(ctx, coin)
	if err != nil {
		return "", err
	}
	hist, histErr := hl.FundingHistory(ctx, coin, 0)
	book, bookErr := hl.Book(ctx, coin)
	w := basis.FundingWindows(hist)
	st := basis.FundingStats(hist)
	perpSide, spotSide := basis.HarvestSide(m.FundingHourly)
	collect := math.Abs(m.FundingAPR())
	be := basis.BreakevenHours(m.FundingHourly, 0.00035)
	f := basis.Absorb(book, bookSide(perpSide), size)

	dirPill := style.BadPill.Render(strings.ToUpper(perpSide))
	if perpSide == "long" {
		dirPill = style.GoodPill.Render("LONG")
	}

	var b strings.Builder
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, style.Banner(coin+" · "+style.Price(m.Mark)))
	if bookErr != nil {
		fmt.Fprintln(&b, style.Dim.Render("  (order book unavailable — fill and slippage figures may read as zero)"))
	}
	if histErr != nil {
		fmt.Fprintln(&b, style.Dim.Render("  (funding history unavailable — trend windows omitted)"))
	}
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, style.Eyebrow("THE CARRY"))
	fmt.Fprintln(&b, style.KV("Setup", fmt.Sprintf("%s %s-PERP · %s spot / hedge", dirPill, coin, spotSide)))
	fmt.Fprintln(&b, style.KV("You collect", style.AcidS.Render(fmt.Sprintf("+%.1f%% APR", collect))))
	fmt.Fprintln(&b, style.KV("Funding now", style.SignedPct(m.FundingAPR(), 1)+style.Dim.Render(" /yr")))
	fmt.Fprintln(&b, style.KV("Trailing avg", fmt.Sprintf("4h %s · 24h %s · 7d %s",
		style.SignedPct(w.H4, 0), style.SignedPct(w.H24, 0), style.SignedPct(w.D7, 0))))
	fmt.Fprintln(&b, style.KV("30d positive", stabColor(st.PosPct)))
	fmt.Fprintln(&b, style.KV("Stability", style.Bar(st.Stability, 12, style.Acid)+fmt.Sprintf(" %.0f", st.Stability*100)))
	beStr := "never — funding ≤ 0"
	if !math.IsInf(be, 1) {
		beStr = fmt.Sprintf("%.1fh of carry", be)
	}
	fmt.Fprintln(&b, style.KV("Fee break-even", beStr))
	fmt.Fprintln(&b)

	fmt.Fprintln(&b, style.Eyebrow(fmt.Sprintf("ABSORPTION · %s", style.USD(size, 0))))
	verdict := style.Good.Render("FILLS OK")
	if f.Exhausted {
		verdict = style.Bad.Render(fmt.Sprintf("TOO BIG — only %s fits", style.USD(f.FilledUSD, 0)))
	} else if f.SlippageBps > 20 {
		verdict = style.Bad.Render("MOVES THE PRICE")
	} else if f.SlippageBps <= 5 {
		verdict = style.Good.Render("FILLS EASILY")
	}
	fmt.Fprintln(&b, style.KV("Verdict", verdict))
	fmt.Fprintln(&b, style.KV("Avg fill", style.Price(f.AvgPx)))
	fmt.Fprintln(&b, style.KV("Slippage", fmt.Sprintf("%.3f%%", f.SlippageBps/100)))
	fmt.Fprintln(&b, style.KV("Book depth used", fmt.Sprintf("%d levels · %.0f%%", f.Levels, f.PctOfBook)))
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, style.Dim.Render("  Perp leg only. On a delta-neutral pair you'd walk the spot book the same way. Not financial advice."))
	fmt.Fprintln(&b)
	return b.String(), nil
}

func stabColor(pos float64) string {
	s := fmt.Sprintf("%.0f%% of the time", pos)
	switch {
	case pos >= 60:
		return style.Good.Render(s)
	case pos < 40:
		return style.Bad.Render(s)
	default:
		return style.Cell.Render(s)
	}
}

func init() {
	spreadCmd.Flags().Float64Var(&spreadSize, "size", 10000, "size (USD) to test book absorption for")
}
