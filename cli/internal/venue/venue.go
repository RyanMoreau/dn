// Package venue is the adapter contract every exchange implements.
//
// This is the whole lesson of the rewrite: the terminal *reads*
// funding through this interface and the bot *trades* through it. FTX dying
// killed the old bot because the exchange WAS the bot; here a venue is just an
// implementation of Venue, so swapping or adding one is a single file.
package venue

import "context"

// Market is a perpetual market's live snapshot.
type Market struct {
	Coin          string
	Mark          float64
	Oracle        float64
	Premium       float64 // (mark-oracle)/oracle, as a ratio
	FundingHourly float64 // funding rate per hour, decimal
	OpenInterest  float64 // USD notional
	DayVolume     float64 // 24h USD volume
	Change24h     float64 // ratio
	MaxLeverage   int
}

// FundingAPR annualizes the hourly funding rate to a percent (HL funds hourly).
func (m Market) FundingAPR() float64 { return m.FundingHourly * 24 * 365 * 100 }

// Level is a single order-book price level.
type Level struct {
	Px float64
	Sz float64
}

// Book is a two-sided order-book snapshot.
type Book struct {
	Bids []Level
	Asks []Level
}

// Mid is the midpoint between best bid and best ask.
func (b Book) Mid() float64 {
	if len(b.Bids) == 0 || len(b.Asks) == 0 {
		return 0
	}
	return (b.Bids[0].Px + b.Asks[0].Px) / 2
}

// Position is an open perp position.
type Position struct {
	Coin          string
	Size          float64 // signed: + long, - short
	EntryPx       float64
	Notional      float64
	UnrealizedPnl float64
	Leverage      float64
	LiquidationPx float64
}

// Side reports "long" or "short" from the signed size.
func (p Position) Side() string {
	if p.Size >= 0 {
		return "long"
	}
	return "short"
}

// Account is an address's perp account snapshot.
type Account struct {
	Value        float64
	Notional     float64
	Withdrawable float64
	Positions    []Position
}

// FundingPoint is one historical funding observation.
type FundingPoint struct {
	Time    int64 // unix seconds
	Funding float64
}

// Venue is the adapter contract. Read methods power the terminal; a future
// Trader interface (place/cancel, signed) powers the bot.
type Venue interface {
	Name() string
	Markets(ctx context.Context) ([]Market, error)
	Market(ctx context.Context, coin string) (Market, error)
	FundingHistory(ctx context.Context, coin string, sinceMs int64) ([]FundingPoint, error)
	Book(ctx context.Context, coin string) (Book, error)
	Account(ctx context.Context, address string) (Account, error)
}
