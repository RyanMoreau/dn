package copilot

import (
	"context"
	"testing"

	"github.com/RyanMoreau/dn/cli/internal/venue"
)

func demoRisk(t *testing.T) RiskReport {
	t.Helper()
	v := DemoVenue{}
	acct, _ := v.Account(context.Background(), DemoAddress())
	board, _ := v.Markets(context.Background())
	markets := map[string]venue.Market{}
	for _, m := range board {
		markets[m.Coin] = m
	}
	hist := map[string][]venue.FundingPoint{}
	for _, p := range acct.Positions {
		h, _ := v.FundingHistory(context.Background(), p.Coin, 0)
		hist[p.Coin] = h
	}
	return AssessRisk(DemoAddress(), acct, markets, hist, DefaultThresholds())
}

// TestAssessRiskDemo pins the shipped demo: a healthy book — every leg collecting,
// clear of liquidation, positive net funding, nothing to de-risk.
func TestAssessRiskDemo(t *testing.T) {
	r := demoRisk(t)

	if r.Overall != LevelOK {
		t.Fatalf("healthy demo should be OK overall, got %s", r.Overall)
	}
	if len(r.Actions) != 0 {
		t.Errorf("healthy demo should need no de-risk actions, got %d", len(r.Actions))
	}
	if r.NetFundingDaily <= 0 {
		t.Errorf("healthy demo should earn positive net funding, got %.2f", r.NetFundingDaily)
	}
	for _, l := range r.Legs {
		if !l.Collecting {
			t.Errorf("%s should be collecting in the healthy demo", l.Coin)
		}
		if l.Level != LevelOK {
			t.Errorf("%s should be OK, got %s (dist %.1f%%)", l.Coin, l.Level, l.DistToLiqPct)
		}
	}
}

// riskyDataset is an inline fixture (not the shipped demo) that exercises the
// alert / de-risk paths: a short whose funding flipped negative and now pays, and
// a leveraged long sitting ~4% from liquidation.
func riskyDataset() (venue.Account, map[string]venue.Market, map[string][]venue.FundingPoint) {
	ah := func(apr float64) float64 { return apr / (24 * 365 * 100) }
	markets := map[string]venue.Market{
		"ETH":  {Coin: "ETH", Mark: 3180, FundingHourly: ah(-41.2), DayVolume: 1.9e9},
		"HYPE": {Coin: "HYPE", Mark: 27.9, FundingHourly: ah(18.4), DayVolume: 210e6},
	}
	acct := venue.Account{
		Value: 200_000, Notional: 188_500, Withdrawable: 3_000,
		Positions: []venue.Position{
			{Coin: "ETH", Size: -56.6, Notional: 180_000, Leverage: 8, LiquidationPx: 3760},
			{Coin: "HYPE", Size: 300.4, Notional: 8_500, Leverage: 10, LiquidationPx: 26.7},
		},
	}
	// ETH funding was positive, then crossed negative recently — a flip against
	// the short leg.
	eth := make([]venue.FundingPoint, 24)
	for i := range eth {
		f := ah(34)
		if i >= 21 {
			f = ah(-41.2)
		}
		eth[i] = venue.FundingPoint{Time: int64(i) * 3600, Funding: f}
	}
	hist := map[string][]venue.FundingPoint{"ETH": eth}
	return acct, markets, hist
}

// TestAssessRiskAlerts covers the escalation and de-risk-plan paths against the
// risky fixture.
func TestAssessRiskAlerts(t *testing.T) {
	acct, markets, hist := riskyDataset()
	r := AssessRisk("0xrisky", acct, markets, hist, DefaultThresholds())

	if r.Overall != LevelDerisk {
		t.Fatalf("overall risk: want DERISK (HYPE near liq), got %s", r.Overall)
	}
	legs := map[string]LegRisk{}
	for _, l := range r.Legs {
		legs[l.Coin] = l
	}
	if hype := legs["HYPE"]; hype.Level != LevelDerisk {
		t.Errorf("HYPE should be DERISK, got %s (dist %.1f%%)", hype.Level, hype.DistToLiqPct)
	}
	if eth := legs["ETH"]; eth.Collecting || !eth.FlippedPay {
		t.Errorf("ETH short should be paying and flipped, got collecting=%v flipped=%v", eth.Collecting, eth.FlippedPay)
	}
	if len(r.Actions) == 0 || r.Actions[0].Coin != "HYPE" || r.Actions[0].Kind != "add_margin" {
		t.Fatalf("plan should lead with add_margin on HYPE, got %+v", r.Actions)
	}
	for i, a := range r.Actions {
		if a.Step != i+1 {
			t.Errorf("action %d has step %d, want %d", i, a.Step, i+1)
		}
	}
	for i := 1; i < len(r.Legs); i++ {
		if r.Legs[i].Level > r.Legs[i-1].Level {
			t.Errorf("legs not sorted worst-first at %d", i)
		}
	}
}
