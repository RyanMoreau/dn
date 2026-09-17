package cmd

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/RyanMoreau/dn/cli/internal/basis"
	"github.com/RyanMoreau/dn/cli/internal/style"
	"github.com/RyanMoreau/dn/cli/internal/venue"
	"github.com/spf13/cobra"
)

var sizeSide string

var sizeCmd = &cobra.Command{
	Use:   "size <coin> <usd>",
	Short: "Can the book absorb your size? Walk the depth and price the fill.",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		out, err := renderSize(cmd.Context(), strings.ToUpper(args[0]), args[1], sizeSide)
		if err != nil {
			return err
		}
		fmt.Print(out)
		return nil
	},
}

// renderSize walks the book for usdArg on the given side and returns the fill
// report as a string, shared by the `size` command and the hub TUI. usdArg is a
// raw string so both callers get the same parse/validation.
func renderSize(ctx context.Context, coin, usdArg, sideArg string) (string, error) {
	usd, err := strconv.ParseFloat(strings.NewReplacer(",", "", "$", "", "_", "").Replace(usdArg), 64)
	if err != nil || usd <= 0 {
		return "", fmt.Errorf("bad size %q — pass a positive USD amount like 25000", usdArg)
	}
	side := strings.ToLower(sideArg)
	if side != "buy" && side != "sell" {
		return "", fmt.Errorf("side must be buy or sell, got %q", sideArg)
	}

	hl := venue.NewHyperliquid()
	book, err := hl.Book(ctx, coin)
	if err != nil {
		return "", err
	}
	f := basis.Absorb(book, side, usd)

	var b strings.Builder
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, style.Banner(fmt.Sprintf("%s · %s %s", coin, strings.ToUpper(side), style.USD(usd, 0))))
	fmt.Fprintln(&b)

	verdict := style.Good.Render("FILLS OK")
	switch {
	case f.Exhausted:
		verdict = style.Bad.Render(fmt.Sprintf("TOO BIG — book only holds %s on this side", style.USD(f.FilledUSD, 0)))
	case f.SlippageBps > 20:
		verdict = style.WheatS.Render("FILLS, BUT MOVES THE PRICE")
	case f.SlippageBps <= 5:
		verdict = style.Good.Render("FILLS EASILY")
	}
	fmt.Fprintln(&b, style.KV("Verdict", verdict))
	fmt.Fprintln(&b, style.KV("Mid", style.Price(f.Mid)+style.Dim.Render("  (you'd "+liftHit(side)+")")))
	fmt.Fprintln(&b, style.KV("Avg fill", style.Price(f.AvgPx)))
	fmt.Fprintln(&b, style.KV("Slippage", slipColor(f.SlippageBps)))
	fmt.Fprintln(&b, style.KV("Worst level", style.Price(f.WorstPx)))
	fmt.Fprintln(&b, style.KV("Filled", fmt.Sprintf("%s of %s", style.USD(f.FilledUSD, 0), style.USD(usd, 0))))
	fmt.Fprintln(&b, style.KV("Depth used", fmt.Sprintf("%d levels · %.0f%% of that side", f.Levels, f.PctOfBook)))
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, style.Dim.Render("  Snapshot of the live L2 book. Real fills depend on what's resting when you send. Not financial advice."))
	fmt.Fprintln(&b)
	return b.String(), nil
}

func liftHit(side string) string {
	if side == "buy" {
		return "lift the asks"
	}
	return "hit the bids"
}

func slipColor(bps float64) string {
	s := fmt.Sprintf("%.3f%% (%.1f bps)", bps/100, bps)
	switch {
	case bps <= 5:
		return style.Good.Render(s)
	case bps > 20:
		return style.Bad.Render(s)
	default:
		return style.WheatS.Render(s)
	}
}

func init() {
	sizeCmd.Flags().StringVar(&sizeSide, "side", "buy", "which side you'd take: buy (lift asks) or sell (hit bids)")
}
