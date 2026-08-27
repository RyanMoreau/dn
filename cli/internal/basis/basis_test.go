package basis

import (
	"math"
	"testing"

	"github.com/RyanMoreau/dn/cli/internal/venue"
)

func approx(a, b, eps float64) bool { return math.Abs(a-b) < eps }

func TestAnnualizeAPR(t *testing.T) {
	// 0.0000125/hr * 8760 * 100 = 10.95%
	if got := AnnualizeAPR(0.0000125); !approx(got, 10.95, 0.01) {
		t.Errorf("AnnualizeAPR = %v, want 10.95", got)
	}
	if got := AnnualizeAPR(0); got != 0 {
		t.Errorf("AnnualizeAPR(0) = %v, want 0", got)
	}
}

func TestHarvestSide(t *testing.T) {
	if s, h := HarvestSide(0.001); s != "short" || h != "long" {
		t.Errorf("positive funding -> %s/%s, want short/long", s, h)
	}
	if s, h := HarvestSide(-0.001); s != "long" || h != "short" {
		t.Errorf("negative funding -> %s/%s, want long/short", s, h)
	}
}

func TestBreakevenHours(t *testing.T) {
	// cost = 0.00035*2*2 = 0.0014; funding 0.0001/hr -> 14h
	if got := BreakevenHours(0.0001, 0.00035); !approx(got, 14, 0.001) {
		t.Errorf("BreakevenHours = %v, want 14", got)
	}
	// negative funding: absolute value used (you take the long side)
	if got := BreakevenHours(-0.0001, 0.00035); !approx(got, 14, 0.001) {
		t.Errorf("BreakevenHours(neg) = %v, want 14", got)
	}
	if got := BreakevenHours(0, 0.00035); !math.IsInf(got, 1) {
		t.Errorf("BreakevenHours(0) = %v, want +Inf", got)
	}
}

func TestAbsorb(t *testing.T) {
	// asks: 100@1, 101@1 => $201 depth. Buy $150: fill all of L1 ($100) + $50 of L2.
	book := venue.Book{
		Bids: []venue.Level{{Px: 99, Sz: 2}},
		Asks: []venue.Level{{Px: 100, Sz: 1}, {Px: 101, Sz: 1}},
	}
	f := Absorb(book, "buy", 150)
	if f.Exhausted {
		t.Fatalf("should not be exhausted: %+v", f)
	}
	if f.Levels != 2 {
		t.Errorf("levels = %d, want 2", f.Levels)
	}
	// base = 100/100 + 50/101 = 1 + 0.4950 = 1.4950; avg = 150/1.4950 = 100.33
	if !approx(f.BaseSize, 1.495, 0.001) {
		t.Errorf("baseSize = %v, want ~1.495", f.BaseSize)
	}
	if f.AvgPx <= 100 || f.AvgPx >= 101 {
		t.Errorf("avgPx = %v, want between 100 and 101", f.AvgPx)
	}
	// mid = (99+100)/2 = 99.5; slip vs mid should be positive
	if f.SlippageBps <= 0 {
		t.Errorf("slippage = %v, want > 0", f.SlippageBps)
	}
}

func TestAbsorbExhausted(t *testing.T) {
	book := venue.Book{Asks: []venue.Level{{Px: 100, Sz: 1}}} // $100 depth
	f := Absorb(book, "buy", 500)
	if !f.Exhausted {
		t.Error("expected exhausted")
	}
	if !approx(f.ShortfallUSD, 400, 1) {
		t.Errorf("shortfall = %v, want ~400", f.ShortfallUSD)
	}
}

func TestFundingStats(t *testing.T) {
	// all positive, constant -> posPct 100, stability 1
	hist := []venue.FundingPoint{{Time: 1, Funding: 0.001}, {Time: 2, Funding: 0.001}, {Time: 3, Funding: 0.001}}
	s := FundingStats(hist)
	if !approx(s.PosPct, 100, 0.01) {
		t.Errorf("posPct = %v, want 100", s.PosPct)
	}
	if !approx(s.Stability, 1, 0.01) {
		t.Errorf("stability = %v, want 1 (zero variance)", s.Stability)
	}
}

func TestFundingWindows(t *testing.T) {
	// 8 hourly points at 0.001; 4h window avg = 0.001 -> 0.001*8760*100 = 876% APR
	var hist []venue.FundingPoint
	base := int64(1_000_000)
	for i := int64(0); i < 8; i++ {
		hist = append(hist, venue.FundingPoint{Time: base + i*3600, Funding: 0.001})
	}
	w := FundingWindows(hist)
	if !approx(w.H4, 876, 0.01) {
		t.Errorf("H4 = %v, want 876", w.H4)
	}
}
