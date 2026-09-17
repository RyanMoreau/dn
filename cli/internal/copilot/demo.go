package copilot

import (
	"context"
	"fmt"
	"time"

	"github.com/RyanMoreau/dn/cli/internal/venue"
)

// DemoVenue is a canned, offline Venue for recording `dn copilot --demo`. It's a
// healthy, well-run book: three legs all collecting funding on the right side,
// clear of liquidation, earning positive net funding — plus idle cash the board
// has a good home for. So the run leads green ("you're doing well, here's an
// idea") rather than with alarms. Nothing here is scripted output: the analyzer
// runs on this data exactly as it runs on a live wallet. (The alert / de-risk
// paths are exercised by inline fixtures in the tests, not by this fixture.)
type DemoVenue struct{}

func (DemoVenue) Name() string { return "Hyperliquid (demo)" }

// aprHourly converts an annualized funding percent to the hourly decimal HL uses.
func aprHourly(apr float64) float64 { return apr / (24 * 365 * 100) }

const demoAddress = "0xC0FFEE0000000000000000000000000000DEMO"

func (DemoVenue) Markets(_ context.Context) ([]venue.Market, error) {
	mk := func(coin string, mark, apr, vol float64, lev int) venue.Market {
		return venue.Market{
			Coin: coin, Mark: mark, Oracle: mark,
			FundingHourly: aprHourly(apr),
			DayVolume:     vol, MaxLeverage: lev,
			OpenInterest: vol * 0.4,
		}
	}
	return []venue.Market{
		mk("ETH", 3180, 18.4, 1.9e9, 25),        // held short, funding positive → collecting
		mk("SOL", 154.8, -40.0, 640e6, 20),      // held long, funding negative → collecting
		mk("BTC", 61850, 11.8, 3.4e9, 40),       // held short, funding positive → collecting
		mk("kPEPE", 0.0000121, 118.6, 88e6, 10), // not held — the board's best carry
		mk("DOGE", 0.132, 6.2, 420e6, 20),
		mk("ARB", 0.71, 4.1, 34e6, 20),
	}, nil
}

func (d DemoVenue) Market(ctx context.Context, coin string) (venue.Market, error) {
	ms, _ := d.Markets(ctx)
	for _, m := range ms {
		if m.Coin == coin {
			return m, nil
		}
	}
	return venue.Market{}, fmt.Errorf("market %q not found", coin)
}

func (DemoVenue) FundingHistory(_ context.Context, coin string, _ int64) ([]venue.FundingPoint, error) {
	now := time.Now().Unix()
	pts := make([]venue.FundingPoint, 24)
	for i := range 24 {
		t := now - int64(24-i)*3600
		var f float64
		switch coin {
		case "ETH":
			f = aprHourly(18.4) // steady positive — short collects, no flip
		case "SOL":
			f = aprHourly(-40.0) // steady negative — long collects
		case "BTC":
			f = aprHourly(11.8)
		default:
			f = 0
		}
		pts[i] = venue.FundingPoint{Time: t, Funding: f}
	}
	return pts, nil
}

func (DemoVenue) Book(ctx context.Context, coin string) (venue.Book, error) {
	// A believable ladder around kPEPE's mark, deep enough to absorb the idle
	// size with a few bps of slippage.
	mid := 0.0000121
	if coin != "kPEPE" {
		if m, err := (DemoVenue{}).Market(ctx, coin); err == nil {
			mid = m.Mark
		}
	}
	var bids, asks []venue.Level
	for i := range 12 {
		step := float64(i) * 0.0004
		bids = append(bids, venue.Level{Px: mid * (1 - step), Sz: 9.0e8})
		asks = append(asks, venue.Level{Px: mid * (1 + step), Sz: 9.0e8})
	}
	return venue.Book{Bids: bids, Asks: asks}, nil
}

func (DemoVenue) Account(_ context.Context, address string) (venue.Account, error) {
	return venue.Account{
		Value:        380_000,
		Notional:     270_000,
		Withdrawable: 48_200,
		Positions: []venue.Position{
			// All three collect funding on the right side, healthy leverage, well
			// clear of liquidation, sitting on gains.
			{Coin: "ETH", Size: -37.7, EntryPx: 3402, Notional: 120_000, UnrealizedPnl: 8_320, Leverage: 3, LiquidationPx: 4400},
			{Coin: "SOL", Size: 581.4, EntryPx: 140.0, Notional: 90_000, UnrealizedPnl: 8_610, Leverage: 2, LiquidationPx: 95.0},
			{Coin: "BTC", Size: -0.9701, EntryPx: 63_000, Notional: 60_000, UnrealizedPnl: 1_115, Leverage: 3, LiquidationPx: 82_000},
		},
	}, nil
}

// DemoAddress is the placeholder shown for the demo wallet.
func DemoAddress() string { return demoAddress }
