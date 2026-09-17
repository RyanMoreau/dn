package cmd

import (
	"context"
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
		out, err := renderHarvest(cmd.Context(), strings.ToUpper(args[0]), args[1], harvestFee, harvestLive)
		if err != nil {
			return err
		}
		fmt.Print(out)
		return nil
	},
}

// renderHarvest returns the delta-neutral carry plan as a string, shared by the
// `harvest` command and the hub TUI. usdArg is raw so both callers parse alike.
func renderHarvest(ctx context.Context, coin, usdArg string, fee float64, live bool) (string, error) {
	usd, err := strconv.ParseFloat(strings.NewReplacer(",", "", "$", "", "_", "").Replace(usdArg), 64)
	if err != nil || usd <= 0 {
		return "", fmt.Errorf("bad size %q — pass a positive USD amount like 25000", usdArg)
	}

	hl := venue.NewHyperliquid()
	m, err := hl.Market(ctx, coin)
	if err != nil {
		return "", err
	}
	book, bookErr := hl.Book(ctx, coin)
	hist, histErr := hl.FundingHistory(ctx, coin, 0)
	st := basis.FundingStats(hist)

	perpSide, spotSide := basis.HarvestSide(m.FundingHourly)
	collectAPR := math.Abs(m.FundingAPR())
	// Perp leg: the side we take on the perp. long -> lift asks, short -> hit bids.
	perpFill := basis.Absorb(book, bookSide(perpSide), usd)
	// Spot/hedge leg walks the opposite direction for the same notional.
	spotFill := basis.Absorb(book, bookSide(spotSide), usd)

	dailyUSD := usd * math.Abs(m.FundingHourly) * 24
	yearlyUSD := usd * collectAPR / 100
	roundTripFee := usd * fee * 4 // two legs, in and out
	be := basis.BreakevenHours(m.FundingHourly, fee)

	dirPill := style.BadPill.Render("SHORT")
	if perpSide == "long" {
		dirPill = style.GoodPill.Render("LONG")
	}

	mode := style.WheatS.Render("DRY-RUN") + style.Dim.Render("  (places nothing)")
	if live {
		mode = style.Bad.Render("LIVE REQUESTED")
	}

	var b strings.Builder
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, style.Banner(fmt.Sprintf("harvest %s · %s", coin, style.USD(usd, 0))))
	fmt.Fprintln(&b, style.KV("Mode", mode))
	if bookErr != nil {
		fmt.Fprintln(&b, style.Dim.Render("  (order book unavailable — fill and slippage figures may read as zero)"))
	}
	if histErr != nil {
		fmt.Fprintln(&b, style.Dim.Render("  (funding history unavailable — trend and stability omitted)"))
	}
	fmt.Fprintln(&b)

	fmt.Fprintln(&b, style.Eyebrow("THE PLAN"))
	fmt.Fprintln(&b, style.KV("Perp leg", fmt.Sprintf("%s %s-PERP  @ ~%s", dirPill, coin, style.Price(perpFill.AvgPx))))
	fmt.Fprintln(&b, style.KV("Hedge leg", fmt.Sprintf("%s %s spot/inverse  @ ~%s", strings.ToUpper(spotSide), coin, style.Price(spotFill.AvgPx))))
	fmt.Fprintln(&b, style.KV("Why this side", fmt.Sprintf("funding is %s → it pays %s",
		style.SignedPct(m.FundingAPR(), 1), paysWho(m.FundingHourly))))
	fmt.Fprintln(&b)

	fmt.Fprintln(&b, style.Eyebrow("THE CARRY"))
	fmt.Fprintln(&b, style.KV("Collect", style.AcidS.Render(fmt.Sprintf("+%.1f%% APR", collectAPR))))
	fmt.Fprintln(&b, style.KV("Est. / day", style.Good.Render(style.USD(dailyUSD, 2))+style.Dim.Render("  at current funding")))
	fmt.Fprintln(&b, style.KV("Est. / year", style.Good.Render(style.USD(yearlyUSD, 0))+style.Dim.Render("  if it holds")))
	fmt.Fprintln(&b, style.KV("Round-trip fee", style.Bad.Render("-"+style.USD(roundTripFee, 2))))
	beStr := style.Bad.Render("never — funding ≤ 0 on this side")
	if !math.IsInf(be, 1) {
		beStr = fmt.Sprintf("%.1fh of carry covers fees", be)
	}
	fmt.Fprintln(&b, style.KV("Break-even", beStr))
	fmt.Fprintln(&b, style.KV("30d stability", style.Bar(st.Stability, 12, style.Acid)+fmt.Sprintf("  %.0f%% positive", st.PosPct)))
	fmt.Fprintln(&b)

	fmt.Fprintln(&b, style.Eyebrow("ABSORPTION"))
	fmt.Fprintln(&b, style.KV("Perp fill", absorbLine(perpFill)))
	fmt.Fprintln(&b, style.KV("Hedge fill", absorbLine(spotFill)))
	if perpFill.Exhausted || spotFill.Exhausted {
		fmt.Fprintln(&b, style.KV("", style.Bad.Render("book can't fully absorb this size — split it or size down")))
	}
	fmt.Fprintln(&b)

	if !live {
		fmt.Fprintln(&b, lipgloss.NewStyle().Foreground(style.Muted).Render(
			"  Dry-run only. Pass --live to arm execution (requires DN_PRIVATE_KEY). Not financial advice."))
		fmt.Fprintln(&b)
		return b.String(), nil
	}

	// --- live path: gated, key from env only, and intentionally not wired to
	// signing/order placement. Execution is the one thing that can't be tested
	// safely, so it's left as a clearly-marked extension point.
	key := os.Getenv("DN_PRIVATE_KEY")
	if key == "" {
		return "", fmt.Errorf("--live needs a signing key in DN_PRIVATE_KEY (env only — never pass a key on the command line)")
	}
	fmt.Fprintln(&b, style.Bad.Render("  LIVE execution is not wired in this build."))
	fmt.Fprintln(&b, style.Dim.Render("  Order signing + placement is the venue adapter's write half (Venue.Place),"))
	fmt.Fprintln(&b, style.Dim.Render("  deliberately unimplemented here: it can't be tested without risking real"))
	fmt.Fprintln(&b, style.Dim.Render("  funds. The key was read from env and immediately discarded. Nothing was sent."))
	fmt.Fprintln(&b)
	return b.String(), nil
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
