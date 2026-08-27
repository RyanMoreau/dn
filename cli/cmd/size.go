package cmd

import (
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
		coin := strings.ToUpper(args[0])
		usd, err := strconv.ParseFloat(strings.NewReplacer(",", "", "$", "", "_", "").Replace(args[1]), 64)
		if err != nil || usd <= 0 {
			return fmt.Errorf("bad size %q — pass a positive USD amount like 25000", args[1])
		}
		side := strings.ToLower(sizeSide)
		if side != "buy" && side != "sell" {
			return fmt.Errorf("--side must be buy or sell, got %q", sizeSide)
		}

		hl := venue.NewHyperliquid()
		book, err := hl.Book(coin)
		if err != nil {
			return err
		}
		f := basis.Absorb(book, side, usd)

		fmt.Println()
		fmt.Println(style.Banner(fmt.Sprintf("%s · %s %s", coin, strings.ToUpper(side), style.USD(usd, 0))))
		fmt.Println()

		verdict := style.Good.Render("FILLS OK")
		switch {
		case f.Exhausted:
			verdict = style.Bad.Render(fmt.Sprintf("TOO BIG — book only holds %s on this side", style.USD(f.FilledUSD, 0)))
		case f.SlippageBps > 20:
			verdict = style.WheatS.Render("FILLS, BUT MOVES THE PRICE")
		case f.SlippageBps <= 5:
			verdict = style.Good.Render("FILLS EASILY")
		}
		fmt.Println(style.KV("Verdict", verdict))
		fmt.Println(style.KV("Mid", style.Price(f.Mid)+style.Dim.Render("  (you'd "+liftHit(side)+")")))
		fmt.Println(style.KV("Avg fill", style.Price(f.AvgPx)))
		fmt.Println(style.KV("Slippage", slipColor(f.SlippageBps)))
		fmt.Println(style.KV("Worst level", style.Price(f.WorstPx)))
		fmt.Println(style.KV("Filled", fmt.Sprintf("%s of %s", style.USD(f.FilledUSD, 0), style.USD(usd, 0))))
		fmt.Println(style.KV("Depth used", fmt.Sprintf("%d levels · %.0f%% of that side", f.Levels, f.PctOfBook)))
		fmt.Println()
		fmt.Println(style.Dim.Render("  Snapshot of the live L2 book. Real fills depend on what's resting when you send. Not financial advice."))
		fmt.Println()
		return nil
	},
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
