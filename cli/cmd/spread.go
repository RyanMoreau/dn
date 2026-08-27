package cmd

import (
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
		coin := strings.ToUpper(args[0])
		hl := venue.NewHyperliquid()
		m, err := hl.Market(coin)
		if err != nil {
			return err
		}
		hist, _ := hl.FundingHistory(coin, 0)
		book, _ := hl.Book(coin)
		w := basis.FundingWindows(hist)
		st := basis.FundingStats(hist)
		perpSide, spotSide := basis.HarvestSide(m.FundingHourly)
		collect := math.Abs(m.FundingAPR())
		be := basis.BreakevenHours(m.FundingHourly, 0.00035)
		f := basis.Absorb(book, bookSide(perpSide), spreadSize)

		dirPill := style.BadPill.Render(strings.ToUpper(perpSide))
		if perpSide == "long" {
			dirPill = style.GoodPill.Render("LONG")
		}

		fmt.Println()
		fmt.Println(style.Banner(coin + " · " + style.Price(m.Mark)))
		fmt.Println()
		fmt.Println(style.Eyebrow("THE CARRY"))
		fmt.Println(style.KV("Setup", fmt.Sprintf("%s %s-PERP · %s spot / hedge", dirPill, coin, spotSide)))
		fmt.Println(style.KV("You collect", style.AcidS.Render(fmt.Sprintf("+%.1f%% APR", collect))))
		fmt.Println(style.KV("Funding now", style.SignedPct(m.FundingAPR(), 1)+style.Dim.Render(" /yr")))
		fmt.Println(style.KV("Trailing avg", fmt.Sprintf("4h %s · 24h %s · 7d %s",
			style.SignedPct(w.H4, 0), style.SignedPct(w.H24, 0), style.SignedPct(w.D7, 0))))
		fmt.Println(style.KV("30d positive", stabColor(st.PosPct)))
		fmt.Println(style.KV("Stability", style.Bar(st.Stability, 12, style.Acid)+fmt.Sprintf(" %.0f", st.Stability*100)))
		beStr := "never — funding ≤ 0"
		if !math.IsInf(be, 1) {
			beStr = fmt.Sprintf("%.1fh of carry", be)
		}
		fmt.Println(style.KV("Fee break-even", beStr))
		fmt.Println()

		fmt.Println(style.Eyebrow(fmt.Sprintf("ABSORPTION · %s", style.USD(spreadSize, 0))))
		verdict := style.Good.Render("FILLS OK")
		if f.Exhausted {
			verdict = style.Bad.Render(fmt.Sprintf("TOO BIG — only %s fits", style.USD(f.FilledUSD, 0)))
		} else if f.SlippageBps > 20 {
			verdict = style.Bad.Render("MOVES THE PRICE")
		} else if f.SlippageBps <= 5 {
			verdict = style.Good.Render("FILLS EASILY")
		}
		fmt.Println(style.KV("Verdict", verdict))
		fmt.Println(style.KV("Avg fill", style.Price(f.AvgPx)))
		fmt.Println(style.KV("Slippage", fmt.Sprintf("%.3f%%", f.SlippageBps/100)))
		fmt.Println(style.KV("Book depth used", fmt.Sprintf("%d levels · %.0f%%", f.Levels, f.PctOfBook)))
		fmt.Println()
		fmt.Println(style.Dim.Render("  Perp leg only. On a delta-neutral pair you'd walk the spot book the same way. Not financial advice."))
		fmt.Println()
		return nil
	},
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
