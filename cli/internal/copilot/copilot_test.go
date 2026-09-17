package copilot

import (
	"context"
	"strings"
	"testing"

	"github.com/RyanMoreau/dn/cli/internal/basis"
	"github.com/RyanMoreau/dn/cli/internal/venue"
)

// demoInput gathers the canned venue into an analyzer Input the same way the
// command does at runtime.
func demoInput(t *testing.T) Input {
	t.Helper()
	v := DemoVenue{}
	acct, err := v.Account(context.Background(), DemoAddress())
	if err != nil {
		t.Fatalf("account: %v", err)
	}
	board, err := v.Markets(context.Background())
	if err != nil {
		t.Fatalf("markets: %v", err)
	}
	markets := map[string]venue.Market{}
	for _, m := range board {
		markets[m.Coin] = m
	}
	hist := map[string][]venue.FundingPoint{}
	for _, p := range acct.Positions {
		h, _ := v.FundingHistory(context.Background(), p.Coin, 0)
		hist[p.Coin] = h
	}
	in := Input{Account: acct, Markets: markets, History: hist, Fee: 0.00035, IdleUSD: acct.Withdrawable}
	if coin, m, ok := BestCarry(markets, 1_000_000); ok && acct.Withdrawable >= IdleFloor {
		side := "buy"
		if ps, _ := basis.HarvestSide(m.FundingHourly); ps == "short" {
			side = "sell"
		}
		bk, _ := v.Book(context.Background(), coin)
		in.IdleCoin = coin
		in.IdleFill = basis.Absorb(bk, side, acct.Withdrawable)
	}
	return in
}

// TestAnalyzeDemo pins the shipped demo: a healthy book that leads green — every
// held leg collecting, an idle-cash opportunity, positive net funding, and no
// alerts or warnings.
func TestAnalyzeDemo(t *testing.T) {
	fs := Analyze(demoInput(t))
	if len(fs) == 0 {
		t.Fatal("expected findings, got none")
	}

	// Ranked non-decreasing by kind, and nothing urgent — so it opens on GOOD.
	for i := 1; i < len(fs); i++ {
		if fs[i].Kind < fs[i-1].Kind {
			t.Fatalf("findings not sorted by kind at %d", i)
		}
	}
	if fs[0].Kind != Good {
		t.Errorf("healthy demo should lead with a GOOD finding, got %v: %q", fs[0].Kind, fs[0].Title)
	}

	want := map[string]Kind{
		"ETH SHORT — collecting funding": Good, // positive funding, short collects
		"SOL LONG — collecting funding":  Good, // negative funding, long collects
		"BTC SHORT — collecting funding": Good, // positive funding, short collects
	}
	got := map[string]Kind{}
	var sawIdle, sawNet bool
	for _, f := range fs {
		got[f.Title] = f.Kind
		if f.Kind == Alert || f.Kind == Warn {
			t.Errorf("healthy demo should raise no %v findings, got %q", f.Kind, f.Title)
		}
		if strings.Contains(f.Title, "idle") {
			sawIdle = true
			if f.Kind != Idea || !strings.Contains(f.Detail, "kPEPE") {
				t.Errorf("idle finding should be an Idea pointing at kPEPE, got %v %q", f.Kind, f.Detail)
			}
		}
		if strings.Contains(f.Title, "Net funding") {
			sawNet = true
			if !strings.Contains(f.Detail, "+$") {
				t.Errorf("net funding should be positive, got %q", f.Detail)
			}
		}
	}
	for title, kind := range want {
		if got[title] != kind {
			t.Errorf("finding %q: want %v, got %v", title, kind, got[title])
		}
	}
	if !sawIdle {
		t.Error("expected an idle-capital Idea")
	}
	if !sawNet {
		t.Error("expected a net-funding Info line")
	}
}

// TestAnalyzeAlerts covers the paying / flip / liquidation finding paths against
// an inline risky fixture (see riskyDataset in risk_test.go).
func TestAnalyzeAlerts(t *testing.T) {
	acct, markets, hist := riskyDataset()
	fs := Analyze(Input{Account: acct, Markets: markets, History: hist, Fee: 0.00035})
	if fs[0].Kind != Alert {
		t.Errorf("risky book should lead with an Alert, got %v", fs[0].Kind)
	}
	var payETH, flipETH, liqHYPE bool
	for _, f := range fs {
		switch {
		case f.Title == "ETH SHORT — paying funding" && f.Kind == Alert:
			payETH = true
		case strings.Contains(f.Title, "ETH funding flipped") && f.Kind == Alert:
			flipETH = true
		case strings.Contains(f.Title, "HYPE liquidation") && f.Kind == Alert:
			liqHYPE = true
		}
	}
	if !payETH {
		t.Error("expected ETH paying-funding Alert")
	}
	if !flipETH {
		t.Error("expected ETH funding-flip Alert")
	}
	if !liqHYPE {
		t.Error("expected HYPE near-liquidation Alert")
	}
}

func TestBestCarry(t *testing.T) {
	board, _ := DemoVenue{}.Markets(context.Background())
	markets := map[string]venue.Market{}
	for _, m := range board {
		markets[m.Coin] = m
	}
	coin, mk, ok := BestCarry(markets, 1_000_000)
	if !ok {
		t.Fatal("expected a best-carry pick")
	}
	if coin != "kPEPE" {
		t.Errorf("best carry should be kPEPE (highest |APR| over the vol floor), got %s", coin)
	}
	if mk.FundingAPR() <= 0 {
		t.Errorf("kPEPE funding should be positive, got %v", mk.FundingAPR())
	}
}
