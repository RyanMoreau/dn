// Package copilot turns a wallet's live snapshot into ranked, plain-English
// findings — "here's what I'd raise" over an account's open book and the funding
// board. It is the brain behind `dn copilot`: pure functions over data the venue
// adapter already returns, so it is testable the same way `basis` is, and the
// TUI is just a narrator on top.
//
// It never says "place this trade". Every finding is framed through the funding
// carry the whole tool is about: which side collects, which side pays, what's
// idle, and what's at risk. Read-only, not financial advice.
package copilot

import (
	"fmt"
	"math"

	"github.com/RyanMoreau/dn/cli/internal/basis"
	"github.com/RyanMoreau/dn/cli/internal/style"
	"github.com/RyanMoreau/dn/cli/internal/venue"
)

// Kind ranks a finding by how much it wants your attention. Lower sorts first.
type Kind int

const (
	Alert Kind = iota // money bleeding or real risk — act
	Warn              // worth watching — a flip, a fade
	Good              // confirmation you're on the right side
	Idea              // an opportunity to do better
	Info              // context, no action
)

func (k Kind) Tag() string {
	switch k {
	case Alert:
		return "ALERT"
	case Warn:
		return "WATCH"
	case Idea:
		return "IDEA"
	case Good:
		return "GOOD"
	default:
		return "INFO"
	}
}

// Finding is one thing the copilot would raise.
type Finding struct {
	Kind   Kind
	Coin   string // "" for account-level findings
	Title  string
	Detail string
}

// Input is everything the analyzer reasons over — all of it fetched read-only
// through the venue adapter by the caller, then handed in as pure data.
type Input struct {
	Account venue.Account
	Markets map[string]venue.Market         // by coin, the whole board
	History map[string][]venue.FundingPoint // by coin, for held markets
	Fee     float64                         // taker fee per leg, for break-even

	// Idle-capital plan: the caller picks the best carry (BestCarry) and walks
	// its book (basis.Absorb) for the withdrawable size, then passes both in so
	// the finding can quote real slippage.
	IdleUSD  float64
	IdleCoin string
	IdleFill basis.Fill
}

// IdleFloor is the withdrawable below which idle capital isn't worth flagging.
const IdleFloor = 500

// liqNear flags a liquidation price within this fraction of mark.
const liqNear = 0.15

// flipWindowH is how recent a funding sign-flip has to be to call it out.
const flipWindowH = 24

// Analyze produces the ranked findings for a wallet snapshot.
func Analyze(in Input) []Finding {
	var out []Finding
	var netDaily float64

	for _, p := range in.Account.Positions {
		m, ok := in.Markets[p.Coin]
		if !ok {
			continue
		}
		notional := math.Abs(p.Notional)
		apr := m.FundingAPR()
		side := p.Side()

		// Funding P&L per day for this leg: a short receives funding when it's
		// positive, a long pays it (and vice-versa). Positive = collecting.
		daily := notional * m.FundingHourly * 24
		if side == "long" {
			daily = -daily
		}
		netDaily += daily

		out = append(out, positionFinding(p, m, apr, daily))

		if f := flipFinding(p, in.History[p.Coin], side); f != nil {
			out = append(out, *f)
		}
		if f := liqFinding(p, m); f != nil {
			out = append(out, *f)
		}
	}

	if f := idleFinding(in); f != nil {
		out = append(out, *f)
	}

	if len(in.Account.Positions) > 0 {
		out = append(out, Finding{
			Kind:  Info,
			Title: "Net funding on the open book",
			Detail: fmt.Sprintf("%s/day across %d position(s) at current rates — before price moves, before fees.",
				signedUSDDay(netDaily), len(in.Account.Positions)),
		})
	}

	sortByKind(out)
	return out
}

func positionFinding(p venue.Position, m venue.Market, apr, daily float64) Finding {
	side := p.Side()
	upper := sideUpper(side)

	// Near-zero funding: neither side is meaningfully paying, so don't frame it
	// as a carry win or loss.
	if math.Abs(apr) < 1 {
		return Finding{
			Kind:  Info,
			Coin:  p.Coin,
			Title: fmt.Sprintf("%s %s — funding is flat", p.Coin, upper),
			Detail: fmt.Sprintf("%s APR right now; the carry is roughly a wash on this leg.",
				style.SignedPct(apr, 1)),
		}
	}

	paySide, _ := basis.HarvestSide(m.FundingHourly) // side that collects
	if side == paySide {
		return Finding{
			Kind:  Good,
			Coin:  p.Coin,
			Title: fmt.Sprintf("%s %s — collecting funding", p.Coin, upper),
			Detail: fmt.Sprintf("+%s/day at %s APR. You hold the side that gets paid — this is the right side of the carry.",
				style.USD(math.Abs(daily), 0), style.SignedPct(apr, 1)),
		}
	}
	return Finding{
		Kind:  Alert,
		Coin:  p.Coin,
		Title: fmt.Sprintf("%s %s — paying funding", p.Coin, upper),
		Detail: fmt.Sprintf("-%s/day at %s APR. For a funding carry this is the wrong side; the paid side here is %s.",
			style.USD(math.Abs(daily), 0), style.SignedPct(apr, 1), paySide),
	}
}

// flipFinding calls out a recent funding sign-flip, which is the sneaky way a
// "safe" carry turns into a bleed without the position changing at all.
func flipFinding(p venue.Position, hist []venue.FundingPoint, side string) *Finding {
	if len(hist) < 2 {
		return nil
	}
	last := hist[len(hist)-1]
	if last.Funding == 0 {
		return nil
	}
	nowSign := last.Funding > 0
	// Walk back to the most recent point on the opposite sign.
	var flipAt int64
	found := false
	for i := len(hist) - 2; i >= 0; i-- {
		if (hist[i].Funding > 0) != nowSign && hist[i].Funding != 0 {
			flipAt = hist[i].Time
			found = true
			break
		}
	}
	if !found {
		return nil
	}
	agoH := float64(last.Time-flipAt) / 3600
	if agoH > flipWindowH || agoH <= 0 {
		return nil
	}

	paySide, _ := basis.HarvestSide(last.Funding)
	nowPaying := side != paySide
	kind := Warn
	verb := "now favors"
	if nowPaying {
		kind = Alert
		verb = "flipped against your"
	}
	return &Finding{
		Kind:  kind,
		Coin:  p.Coin,
		Title: fmt.Sprintf("%s funding flipped ~%s ago", p.Coin, hoursAgo(agoH)),
		Detail: fmt.Sprintf("Rate crossed zero and %s %s leg — funding now pays %s.",
			verb, sideUpper(side), paySide),
	}
}

func liqFinding(p venue.Position, m venue.Market) *Finding {
	if p.LiquidationPx <= 0 || m.Mark <= 0 {
		return nil
	}
	dist := math.Abs(m.Mark-p.LiquidationPx) / m.Mark
	if dist <= 0 || dist > liqNear {
		return nil
	}
	return &Finding{
		Kind:  Alert,
		Coin:  p.Coin,
		Title: fmt.Sprintf("%s liquidation ~%s away", p.Coin, style.Pct(dist*100, 1)),
		Detail: fmt.Sprintf("Mark %s vs liq %s at %.0f× leverage. A flat funding carry shouldn't sit this close to the wall.",
			style.Price(m.Mark), style.Price(p.LiquidationPx), p.Leverage),
	}
}

func idleFinding(in Input) *Finding {
	if in.IdleUSD < IdleFloor || in.IdleCoin == "" {
		return nil
	}
	m, ok := in.Markets[in.IdleCoin]
	if !ok {
		return nil
	}
	apr := m.FundingAPR()
	paySide, _ := basis.HarvestSide(m.FundingHourly)
	be := basis.BreakevenHours(m.FundingHourly, in.Fee)

	detail := fmt.Sprintf("Best carry on the board is %s at %s APR (pays %s). $%s fills at ~%.0f bps over %d level(s); break-even %s. A delta-neutral %s perp against spot would collect it.",
		in.IdleCoin, style.SignedPct(apr, 1), paySide,
		style.Compact(in.IdleUSD), in.IdleFill.SlippageBps, in.IdleFill.Levels,
		breakeven(be), paySide)
	if in.IdleFill.Exhausted {
		detail += fmt.Sprintf(" (book only absorbs $%s of it — size down or split.)", style.Compact(in.IdleFill.FilledUSD))
	}
	return &Finding{
		Kind:   Idea,
		Coin:   in.IdleCoin,
		Title:  fmt.Sprintf("$%s withdrawable is sitting idle", style.Compact(in.IdleUSD)),
		Detail: detail,
	}
}

// BestCarry picks the market with the largest absolute funding that clears a
// volume floor — the strongest carry the board is offering right now.
func BestCarry(markets map[string]venue.Market, minVol float64) (string, venue.Market, bool) {
	var bestCoin string
	var best venue.Market
	found := false
	for coin, m := range markets {
		if m.DayVolume < minVol {
			continue
		}
		if !found || math.Abs(m.FundingAPR()) > math.Abs(best.FundingAPR()) {
			bestCoin, best, found = coin, m, true
		}
	}
	return bestCoin, best, found
}

// --- helpers ---

func sortByKind(f []Finding) {
	// Stable insertion sort by Kind — the slice is tiny and we want ties to keep
	// discovery order (positions in account order, then account-level).
	for i := 1; i < len(f); i++ {
		for j := i; j > 0 && f[j].Kind < f[j-1].Kind; j-- {
			f[j], f[j-1] = f[j-1], f[j]
		}
	}
}

func sideUpper(side string) string {
	if side == "short" {
		return "SHORT"
	}
	return "LONG"
}

func signedUSDDay(x float64) string {
	if x >= 0 {
		return "+" + style.USD(x, 0)
	}
	return "-" + style.USD(math.Abs(x), 0)
}

func hoursAgo(h float64) string {
	if h < 1 {
		return fmt.Sprintf("%dm", int(math.Round(h*60)))
	}
	return fmt.Sprintf("%.0fh", h)
}

func breakeven(h float64) string {
	if math.IsInf(h, 1) {
		return "never"
	}
	if h < 1 {
		return fmt.Sprintf("%dm", int(math.Round(h*60)))
	}
	return fmt.Sprintf("%.1fh", h)
}
