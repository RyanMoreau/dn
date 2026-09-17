package copilot

import (
	"fmt"
	"math"
	"sort"

	"github.com/RyanMoreau/dn/cli/internal/basis"
	"github.com/RyanMoreau/dn/cli/internal/venue"
)

// This is the machine-readable half of the copilot: where Analyze returns prose
// findings for a human, AssessRisk returns numbers a watching agent can threshold
// on, plus an ordered de-risk plan. It is what the `dn mcp` server hands to an
// always-on agent so it can tell "fine" from "act now" without re-deriving the
// funding math each tick.
//
// Honesty about scope: this reads one Hyperliquid account's *perp* legs. It does
// not see spot or other-venue hedges, so it never claims to know your true net
// delta — it watches the things a single account actually reveals: how close each
// leg is to liquidation, whether funding has turned against you, and the leverage
// carrying it. Those are the real de-risk triggers.

// RiskLevel escalates from fine to act-now.
type RiskLevel int

const (
	LevelOK RiskLevel = iota
	LevelWatch
	LevelDerisk
)

func (l RiskLevel) String() string {
	switch l {
	case LevelDerisk:
		return "DERISK"
	case LevelWatch:
		return "WATCH"
	default:
		return "OK"
	}
}

// Thresholds tune when a leg escalates. Zero value gives sane defaults via
// DefaultThresholds.
type Thresholds struct {
	DeriskLiqPct float64 // distance-to-liq at/below which a leg is DERISK
	WatchLiqPct  float64 // distance-to-liq at/below which a leg is WATCH
	Fee          float64 // taker fee per leg, for break-even
	MinFundAPR   float64 // |APR| below which funding is treated as flat
}

func DefaultThresholds() Thresholds {
	return Thresholds{DeriskLiqPct: 5, WatchLiqPct: 12, Fee: 0.00035, MinFundAPR: 1}
}

// LegRisk is one perp position's risk snapshot.
type LegRisk struct {
	Coin          string    `json:"coin"`
	Side          string    `json:"side"`
	Notional      float64   `json:"notional_usd"`
	Leverage      float64   `json:"leverage"`
	FundingAPR    float64   `json:"funding_apr_pct"`
	FundingDaily  float64   `json:"funding_daily_usd"` // signed: + collecting, - paying
	Collecting    bool      `json:"collecting"`
	DistToLiqPct  float64   `json:"dist_to_liq_pct"` // 999 if no/none nearby
	FlippedPay    bool      `json:"flipped_to_paying"`
	UnrealizedPnl float64   `json:"unrealized_pnl_usd"`
	Level         RiskLevel `json:"-"`
	LevelStr      string    `json:"level"`
	Reasons       []string  `json:"reasons,omitempty"`
}

// Action is one step of the de-risk ladder, cheapest/most-reversible first.
type Action struct {
	Step      int    `json:"step"`
	Kind      string `json:"kind"` // add_margin, flatten_leg, emergency_close
	Coin      string `json:"coin,omitempty"`
	Detail    string `json:"detail"`
	Rationale string `json:"rationale"`
}

// RiskReport is the whole assessment — the payload the MCP returns.
type RiskReport struct {
	Address         string    `json:"address"`
	AccountValue    float64   `json:"account_value_usd"`
	Notional        float64   `json:"notional_usd"`
	Withdrawable    float64   `json:"withdrawable_usd"`
	NetPerpDeltaUSD float64   `json:"net_perp_delta_usd"` // signed sum of perp legs; NOT true delta (no spot visibility)
	NetFundingDaily float64   `json:"net_funding_daily_usd"`
	Overall         RiskLevel `json:"-"`
	OverallStr      string    `json:"overall"`
	Legs            []LegRisk `json:"legs"`
	Actions         []Action  `json:"actions"`
	Notes           []string  `json:"notes,omitempty"`
}

// AssessRisk turns a wallet snapshot into a thresholded risk report and an
// ordered de-risk plan. Pure over the data the venue adapter already returns.
func AssessRisk(address string, acct venue.Account, markets map[string]venue.Market, history map[string][]venue.FundingPoint, th Thresholds) RiskReport {
	if th == (Thresholds{}) {
		th = DefaultThresholds()
	}
	r := RiskReport{
		Address:      address,
		AccountValue: acct.Value,
		Notional:     acct.Notional,
		Withdrawable: acct.Withdrawable,
		Overall:      LevelOK,
	}

	for _, p := range acct.Positions {
		m, ok := markets[p.Coin]
		if !ok {
			continue
		}
		leg := assessLeg(p, m, history[p.Coin], th)
		r.Legs = append(r.Legs, leg)

		signedNotional := math.Abs(p.Notional)
		if p.Side() == "short" {
			signedNotional = -signedNotional
		}
		r.NetPerpDeltaUSD += signedNotional
		r.NetFundingDaily += leg.FundingDaily
		if leg.Level > r.Overall {
			r.Overall = leg.Level
		}
	}

	// Worst-risk legs first so the report reads top-down by urgency.
	sort.SliceStable(r.Legs, func(i, j int) bool { return r.Legs[i].Level > r.Legs[j].Level })

	r.Actions = planActions(r.Legs, th)
	r.OverallStr = r.Overall.String()
	for i := range r.Legs {
		r.Legs[i].LevelStr = r.Legs[i].Level.String()
	}

	if acct.Notional > 0 && acct.Withdrawable/acct.Notional < 0.1 {
		r.Notes = append(r.Notes, "Thin free-margin buffer: withdrawable is under 10% of open notional, so there's little room to top up a leg before it liquidates.")
	}
	r.Notes = append(r.Notes, "Net perp delta is perp-only — it does not include spot or other-venue hedges, so a hedged book will look directional here.")
	return r
}

func assessLeg(p venue.Position, m venue.Market, hist []venue.FundingPoint, th Thresholds) LegRisk {
	apr := m.FundingAPR()
	daily := math.Abs(p.Notional) * m.FundingHourly * 24
	if p.Side() == "long" {
		daily = -daily
	}
	paySide, _ := basis.HarvestSide(m.FundingHourly)
	collecting := math.Abs(apr) >= th.MinFundAPR && p.Side() == paySide

	dist := 999.0
	if p.LiquidationPx > 0 && m.Mark > 0 {
		dist = math.Abs(m.Mark-p.LiquidationPx) / m.Mark * 100
	}

	leg := LegRisk{
		Coin: p.Coin, Side: p.Side(), Notional: math.Abs(p.Notional),
		Leverage: p.Leverage, FundingAPR: apr, FundingDaily: daily,
		Collecting: collecting, DistToLiqPct: dist, UnrealizedPnl: p.UnrealizedPnl,
		Level: LevelOK,
	}

	// Liquidation proximity — the only DERISK-grade trigger, since price is the
	// thing that actually closes a leg.
	switch {
	case dist <= th.DeriskLiqPct:
		leg.Level = LevelDerisk
		leg.Reasons = append(leg.Reasons, fmt.Sprintf("liquidation only %.1f%% away", dist))
	case dist <= th.WatchLiqPct:
		leg.Level = LevelWatch
		leg.Reasons = append(leg.Reasons, fmt.Sprintf("liquidation %.1f%% away", dist))
	}

	// Funding turned against the leg — a reason to consider unwinding, WATCH-grade.
	if math.Abs(apr) >= th.MinFundAPR && !collecting {
		if leg.Level < LevelWatch {
			leg.Level = LevelWatch
		}
		leg.Reasons = append(leg.Reasons, fmt.Sprintf("paying funding %s/day (%.1f%% APR pays %s)", usdPerDay(daily), apr, paySide))
		leg.FlippedPay = flippedToPaying(hist, p.Side())
		if leg.FlippedPay {
			leg.Reasons = append(leg.Reasons, "funding recently flipped against this leg")
		}
	}
	return leg
}

// flippedToPaying reports whether funding crossed zero within the recent window
// such that the given side is now the one paying.
func flippedToPaying(hist []venue.FundingPoint, side string) bool {
	if len(hist) < 2 {
		return false
	}
	last := hist[len(hist)-1].Funding
	if last == 0 {
		return false
	}
	nowSign := last > 0
	flipped := false
	for i := len(hist) - 2; i >= 0; i-- {
		if hist[i].Funding != 0 && (hist[i].Funding > 0) != nowSign {
			flipped = true
			break
		}
	}
	if !flipped {
		return false
	}
	paySide, _ := basis.HarvestSide(last)
	return side != paySide
}

// planActions walks the de-risk ladder over the assessed legs: add margin to a
// leg near the wall, flatten a leg whose funding turned, emergency-close if it's
// critically close to liquidation. Cheapest, most-reversible steps first.
func planActions(legs []LegRisk, th Thresholds) []Action {
	var acts []Action
	step := 1
	add := func(kind, coin, detail, why string) {
		acts = append(acts, Action{Step: step, Kind: kind, Coin: coin, Detail: detail, Rationale: why})
		step++
	}
	for _, l := range legs {
		if l.DistToLiqPct <= th.DeriskLiqPct {
			add("add_margin", l.Coin,
				fmt.Sprintf("Top up margin on %s or cut its leverage (now %.0f×) to push the liquidation price away.", l.Coin, l.Leverage),
				fmt.Sprintf("Liquidation is only %.1f%% from mark — the cheapest, reversible fix is more margin.", l.DistToLiqPct))
			add("emergency_close", l.Coin,
				fmt.Sprintf("If margin can't be added in time, close %s and its hedge together.", l.Coin),
				"Taking the exit cost now beats a liquidation or ADL that breaks the hedge at the worst price.")
		}
	}
	for _, l := range legs {
		if l.DistToLiqPct > th.DeriskLiqPct && math.Abs(l.FundingAPR) >= th.MinFundAPR && !l.Collecting {
			why := fmt.Sprintf("Funding pays %s here; this leg bleeds %s/day.", oppositeSide(l.Side), usdPerDay(l.FundingDaily))
			if l.FlippedPay {
				why = "Funding flipped against this leg — the carry inverted without the position changing. " + why
			}
			add("flatten_leg", l.Coin,
				fmt.Sprintf("Consider flattening the %s %s leg (or the whole pair) once past break-even.", l.Coin, l.Side),
				why)
		}
	}
	return acts
}

func oppositeSide(s string) string {
	if s == "short" {
		return "longs"
	}
	return "shorts"
}

func usdPerDay(x float64) string {
	if x >= 0 {
		return fmt.Sprintf("+$%.0f", x)
	}
	return fmt.Sprintf("-$%.0f", math.Abs(x))
}
