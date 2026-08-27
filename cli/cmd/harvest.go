package cmd

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/RyanMoreau/dn/cli/internal/basis"
	"github.com/RyanMoreau/dn/cli/internal/style"
	"github.com/RyanMoreau/dn/cli/internal/venue"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"
)

var (
	harvestLive bool
	harvestFee  float64
)

var harvestCmd = &cobra.Command{
	Use:   "harvest <coin> <usd>",
	Short: "Plan a delta-neutral carry: which side, what fills, what it earns. Dry-run by default.",
	Long: style.Banner("harvest — delta-neutral carry planner") + `

Prints the full plan for collecting funding on one market: the correct side to
take (getting this backwards is the expensive mistake), how the book absorbs
your size on each leg, and what the carry earns net of fees.

Dry-run by default — it places nothing. --live is a gated extension point and
reads the signing key from the DN_PRIVATE_KEY env var; it never accepts a key on
the command line and never touches a hardcoded secret.`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		coin := strings.ToUpper(args[0])
		usd, err := strconv.ParseFloat(strings.NewReplacer(",", "", "$", "", "_", "").Replace(args[1]), 64)
		if err != nil || usd <= 0 {
			return fmt.Errorf("bad size %q — pass a positive USD amount like 25000", args[1])
		}

		hl := venue.NewHyperliquid()
		m, err := hl.Market(coin)
		if err != nil {
			return err
		}
		book, _ := hl.Book(coin)
		hist, _ := hl.FundingHistory(coin, 0)
		st := basis.FundingStats(hist)

		perpSide, spotSide := basis.HarvestSide(m.FundingHourly)
		collectAPR := math.Abs(m.FundingAPR())
		// Perp leg: the side we take on the perp. long -> lift asks, short -> hit bids.
		perpFill := basis.Absorb(book, bookSide(perpSide), usd)
		// Spot/hedge leg walks the opposite direction for the same notional.
		spotFill := basis.Absorb(book, bookSide(spotSide), usd)

		dailyUSD := usd * math.Abs(m.FundingHourly) * 24
		yearlyUSD := usd * collectAPR / 100
		roundTripFee := usd * harvestFee * 4 // two legs, in and out
		be := basis.BreakevenHours(m.FundingHourly, harvestFee)

		dirPill := style.BadPill.Render("SHORT")
		if perpSide == "long" {
			dirPill = style.GoodPill.Render("LONG")
		}

		mode := style.WheatS.Render("DRY-RUN") + style.Dim.Render("  (places nothing)")
		if harvestLive {
			mode = style.Bad.Render("LIVE REQUESTED")
		}

		fmt.Println()
		fmt.Println(style.Banner(fmt.Sprintf("harvest %s · %s", coin, style.USD(usd, 0))))
		fmt.Println(style.KV("Mode", mode))
		fmt.Println()

		fmt.Println(style.Eyebrow("THE PLAN"))
		fmt.Println(style.KV("Perp leg", fmt.Sprintf("%s %s-PERP  @ ~%s", dirPill, coin, style.Price(perpFill.AvgPx))))
		fmt.Println(style.KV("Hedge leg", fmt.Sprintf("%s %s spot/inverse  @ ~%s", strings.ToUpper(spotSide), coin, style.Price(spotFill.AvgPx))))
		fmt.Println(style.KV("Why this side", fmt.Sprintf("funding is %s → it pays %s",
			style.SignedPct(m.FundingAPR(), 1), paysWho(m.FundingHourly))))
		fmt.Println()

		fmt.Println(style.Eyebrow("THE CARRY"))
		fmt.Println(style.KV("Collect", style.AcidS.Render(fmt.Sprintf("+%.1f%% APR", collectAPR))))
		fmt.Println(style.KV("Est. / day", style.Good.Render(style.USD(dailyUSD, 2))+style.Dim.Render("  at current funding")))
		fmt.Println(style.KV("Est. / year", style.Good.Render(style.USD(yearlyUSD, 0))+style.Dim.Render("  if it holds")))
		fmt.Println(style.KV("Round-trip fee", style.Bad.Render("-"+style.USD(roundTripFee, 2))))
		beStr := style.Bad.Render("never — funding ≤ 0 on this side")
		if !math.IsInf(be, 1) {
			beStr = fmt.Sprintf("%.1fh of carry covers fees", be)
		}
		fmt.Println(style.KV("Break-even", beStr))
		fmt.Println(style.KV("30d stability", style.Bar(st.Stability, 12, style.Acid)+fmt.Sprintf("  %.0f%% positive", st.PosPct)))
		fmt.Println()

		fmt.Println(style.Eyebrow("ABSORPTION"))
		fmt.Println(style.KV("Perp fill", absorbLine(perpFill)))
		fmt.Println(style.KV("Hedge fill", absorbLine(spotFill)))
		if perpFill.Exhausted || spotFill.Exhausted {
			fmt.Println(style.KV("", style.Bad.Render("book can't fully absorb this size — split it or size down")))
		}
		fmt.Println()

		if !harvestLive {
			fmt.Println(lipgloss.NewStyle().Foreground(style.Muted).Render(
				"  Dry-run only. Pass --live to arm execution (requires DN_PRIVATE_KEY). Not financial advice."))
			fmt.Println()
			return nil
		}

		// --- live path: gated, key from env only, and intentionally not wired to
		// signing/order placement. Execution is the one thing that can't be tested
		// safely, so it's left as a clearly-marked extension point.
		key := os.Getenv("DN_PRIVATE_KEY")
		if key == "" {
			return fmt.Errorf("--live needs a signing key in DN_PRIVATE_KEY (env only — never pass a key on the command line)")
		}
		fmt.Println(style.Bad.Render("  LIVE execution is not wired in this build."))
		fmt.Println(style.Dim.Render("  Order signing + placement is the venue adapter's write half (Venue.Place),"))
		fmt.Println(style.Dim.Render("  deliberately unimplemented here: it can't be tested without risking real"))
		fmt.Println(style.Dim.Render("  funds. The key was read from env and immediately discarded. Nothing was sent."))
		fmt.Println()
		return nil
	},
}

func paysWho(hourly float64) string {
	if hourly >= 0 {
		return style.Good.Render("shorts")
	}
	return style.Bad.Render("longs")
}

func absorbLine(f basis.Fill) string {
	tag := style.Good.Render("ok")
	if f.Exhausted {
		tag = style.Bad.Render("short")
	} else if f.SlippageBps > 20 {
		tag = style.WheatS.Render("slippy")
	}
	return fmt.Sprintf("%s · ~%s avg · %.3f%% slip · %d levels",
		tag, style.Price(f.AvgPx), f.SlippageBps/100, f.Levels)
}

func init() {
	harvestCmd.Flags().BoolVar(&harvestLive, "live", false, "arm live execution (gated; requires DN_PRIVATE_KEY)")
	harvestCmd.Flags().Float64Var(&harvestFee, "fee", 0.00035, "taker fee per leg (fraction, e.g. 0.00035 = 3.5bps)")
}
