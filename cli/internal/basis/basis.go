// Package basis holds the delta-neutral funding math — annualization, book
// absorption, trailing windows, stability, fee break-even. Pure functions,
// unit-tested. (In the old bot this logic was tangled into command files and
// never tested; the size math that decided how much money to deploy was
// unverified. Here it's isolated and covered.)
package basis

import (
	"math"

	"github.com/RyanMoreau/dn/cli/internal/venue"
)

const yearHours = 24 * 365

// AnnualizeAPR turns an hourly funding rate into an annualized percent.
func AnnualizeAPR(hourly float64) float64 { return hourly * yearHours * 100 }

// Fill is the result of walking the book for a target notional.
type Fill struct {
	Mid          float64
	AvgPx        float64
	WorstPx      float64
	BaseSize     float64
	FilledUSD    float64
	RequestedUSD float64
	SlippageBps  float64
	Levels       int
	PctOfBook    float64
	Exhausted    bool
	ShortfallUSD float64
}

// Absorb walks the live book for targetUSD. side "sell" hits bids (go short),
// "buy" lifts asks (go long). Answers "can the book take this size, and at what
// price?" — the reality check the old casino-model laddering never did.
func Absorb(book venue.Book, side string, targetUSD float64) Fill {
	levels := book.Asks
	if side == "sell" {
		levels = book.Bids
	}
	mid := book.Mid()
	var filled, base float64
	worst := mid
	used := 0
	depth := 0.0
	for _, l := range levels {
		depth += l.Px * l.Sz
	}
	for _, l := range levels {
		if filled >= targetUSD {
			break
		}
		lvlUSD := l.Px * l.Sz
		take := math.Min(targetUSD-filled, lvlUSD)
		filled += take
		base += take / l.Px
		worst = l.Px
		used++
	}
	avg := mid
	if base > 0 {
		avg = filled / base
	}
	slip := 0.0
	if mid > 0 {
		if side == "buy" {
			slip = (avg - mid) / mid
		} else {
			slip = (mid - avg) / mid
		}
	}
	exhausted := filled < targetUSD-1
	pct := 0.0
	if depth > 0 {
		pct = math.Min(filled, depth) / depth * 100
	}
	shortfall := 0.0
	if exhausted {
		shortfall = targetUSD - filled
	}
	return Fill{
		Mid: mid, AvgPx: avg, WorstPx: worst, BaseSize: base,
		FilledUSD: filled, RequestedUSD: targetUSD, SlippageBps: slip * 1e4,
		Levels: used, PctOfBook: pct, Exhausted: exhausted, ShortfallUSD: shortfall,
	}
}

// Windows is the trailing average funding (annualized %) over 4h/24h/7d — the
// "is the carry rising or fading" trend.
type Windows struct {
	H4, H24, D7 float64
}

// FundingWindows computes trailing averages from hourly history (ascending).
func FundingWindows(hist []venue.FundingPoint) Windows {
	if len(hist) == 0 {
		return Windows{}
	}
	now := hist[len(hist)-1].Time
	avg := func(hours int64) float64 {
		cutoff := now - hours*3600
		var sum float64
		var n int
		for _, p := range hist {
			if p.Time >= cutoff {
				sum += p.Funding
				n++
			}
		}
		if n == 0 {
			return 0
		}
		return sum / float64(n) * yearHours * 100
	}
	return Windows{H4: avg(4), H24: avg(24), D7: avg(24 * 7)}
}

// Stats summarizes funding over history: mean APR, %positive, and a stability
// score (0..1, mean magnitude vs dispersion).
type Stats struct {
	MeanAPR   float64
	StdAPR    float64
	PosPct    float64
	Stability float64
	N         int
}

func FundingStats(hist []venue.FundingPoint) Stats {
	n := len(hist)
	if n == 0 {
		return Stats{}
	}
	var sum float64
	var pos int
	for _, p := range hist {
		sum += p.Funding
		if p.Funding > 0 {
			pos++
		}
	}
	mean := sum / float64(n)
	var variance float64
	for _, p := range hist {
		variance += (p.Funding - mean) * (p.Funding - mean)
	}
	variance /= float64(n)
	std := math.Sqrt(variance)
	stability := 1.0
	if std > 0 {
		stability = math.Max(0, math.Min(1, math.Abs(mean)/(math.Abs(mean)+std)))
	}
	return Stats{
		MeanAPR:   mean * yearHours * 100,
		StdAPR:    std * yearHours * 100,
		PosPct:    float64(pos) / float64(n) * 100,
		Stability: stability,
		N:         n,
	}
}

// BreakevenHours is how many hours of funding recoup the round-trip cost of a
// delta-neutral pair (two legs, in and out). Returns +Inf if funding is <= 0.
func BreakevenHours(fundingHourly, takerFee float64) float64 {
	cost := takerFee * 2 * 2 // 2 legs, entry + exit
	f := math.Abs(fundingHourly)
	if f == 0 {
		return math.Inf(1)
	}
	return cost / f
}

// HarvestSide returns the profitable delta-neutral perp side for a funding
// rate: positive funding pays shorts, negative pays longs. Getting this
// backwards is the costly mistake, so it's a named, tested function.
func HarvestSide(fundingHourly float64) (perpSide, spotSide string) {
	if fundingHourly >= 0 {
		return "short", "long"
	}
	return "long", "short"
}
