package venue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Binance is a read-only adapter over Binance USDⓈ-M Futures' public endpoints —
// keyless, no signing. It exists to prove the Venue contract: Hyperliquid was the
// first implementation, and a second exchange is *this file*, not a rewrite.
//
// The one real seam the contract exposes: Binance funds every 8 hours, while
// Hyperliquid funds hourly. FundingHourly is normalized to a per-hour rate here
// (rate / interval) so FundingAPR annualizes apples-to-apples across venues —
// getting that wrong would 8x the reported APR. The honest limit is Account():
// a CEX account isn't publicly readable without API keys, unlike Hyperliquid's
// on-chain accounts, so that method returns an error rather than faking it.
type Binance struct {
	client *http.Client
}

func NewBinance() *Binance {
	return &Binance{client: &http.Client{Timeout: 20 * time.Second}}
}

func (b *Binance) Name() string { return "Binance" }

// binanceFundingHours is Binance's funding interval. Most USDⓈ-M perps settle
// every 8h; some newer ones use 4h, which this adapter does not special-case
// (premiumIndex doesn't report the interval) — a documented approximation.
const binanceFundingHours = 8

const binanceBase = "https://fapi.binance.com"

func (b *Binance) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, binanceBase+path, nil)
	if err != nil {
		return fmt.Errorf("binance: new request: %w", err)
	}
	resp, err := b.client.Do(req)
	if err != nil {
		return fmt.Errorf("binance: get %s: %w", path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("binance: status %d: %s", resp.StatusCode, string(data))
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("binance: decode: %w", err)
	}
	return nil
}

// coinToBinance maps a base coin ("BTC") to Binance's USDT-perp symbol.
func coinToBinance(coin string) string { return strings.ToUpper(coin) + "USDT" }

// coinFromUSDT strips a "USDT" quote suffix to recover the base coin; "" if the
// symbol isn't a USDT pair (skip it).
func coinFromUSDT(symbol string) string {
	if !strings.HasSuffix(symbol, "USDT") {
		return ""
	}
	return strings.TrimSuffix(symbol, "USDT")
}

type binancePremium struct {
	Symbol          string `json:"symbol"`
	MarkPrice       string `json:"markPrice"`
	IndexPrice      string `json:"indexPrice"`
	LastFundingRate string `json:"lastFundingRate"`
}

type binanceTicker struct {
	Symbol             string `json:"symbol"`
	QuoteVolume        string `json:"quoteVolume"`
	PriceChangePercent string `json:"priceChangePercent"`
}

func (b *Binance) marketFrom(p binancePremium, quoteVol, changePct float64) Market {
	mark := pf(p.MarkPrice)
	index := pf(p.IndexPrice)
	premium := 0.0
	if index != 0 {
		premium = (mark - index) / index
	}
	return Market{
		Coin:          coinFromUSDT(p.Symbol),
		Mark:          mark,
		Oracle:        index,
		Premium:       premium,
		FundingHourly: pf(p.LastFundingRate) / binanceFundingHours,
		DayVolume:     quoteVol,
		Change24h:     changePct / 100,
	}
}

func (b *Binance) Markets(ctx context.Context) ([]Market, error) {
	var prem []binancePremium
	if err := b.get(ctx, "/fapi/v1/premiumIndex", &prem); err != nil {
		return nil, err
	}
	var tick []binanceTicker
	if err := b.get(ctx, "/fapi/v1/ticker/24hr", &tick); err != nil {
		return nil, err
	}
	vol := make(map[string]binanceTicker, len(tick))
	for _, t := range tick {
		vol[t.Symbol] = t
	}
	out := make([]Market, 0, len(prem))
	for _, p := range prem {
		if coinFromUSDT(p.Symbol) == "" || pf(p.MarkPrice) == 0 {
			continue
		}
		t := vol[p.Symbol]
		out = append(out, b.marketFrom(p, pf(t.QuoteVolume), pf(t.PriceChangePercent)))
	}
	return out, nil
}

func (b *Binance) Market(ctx context.Context, coin string) (Market, error) {
	sym := coinToBinance(coin)
	var p binancePremium
	if err := b.get(ctx, "/fapi/v1/premiumIndex?symbol="+sym, &p); err != nil {
		return Market{}, err
	}
	if p.Symbol == "" {
		return Market{}, fmt.Errorf("market %q not found on Binance", coin)
	}
	var t binanceTicker
	if err := b.get(ctx, "/fapi/v1/ticker/24hr?symbol="+sym, &t); err != nil {
		return Market{}, err
	}
	return b.marketFrom(p, pf(t.QuoteVolume), pf(t.PriceChangePercent)), nil
}

func (b *Binance) FundingHistory(ctx context.Context, coin string, sinceMs int64) ([]FundingPoint, error) {
	if sinceMs == 0 {
		sinceMs = time.Now().Add(-30 * 24 * time.Hour).UnixMilli()
	}
	var raw []struct {
		FundingTime int64  `json:"fundingTime"`
		FundingRate string `json:"fundingRate"`
	}
	url := fmt.Sprintf("/fapi/v1/fundingRate?symbol=%s&startTime=%d&limit=1000", coinToBinance(coin), sinceMs)
	if err := b.get(ctx, url, &raw); err != nil {
		return nil, err
	}
	out := make([]FundingPoint, len(raw))
	for i, r := range raw {
		// Normalize the per-interval rate to per-hour so trailing-window math
		// (basis.FundingWindows) is comparable with hourly-funding venues.
		out[i] = FundingPoint{Time: r.FundingTime / 1000, Funding: pf(r.FundingRate) / binanceFundingHours}
	}
	return out, nil
}

func (b *Binance) Book(ctx context.Context, coin string) (Book, error) {
	var raw struct {
		Bids [][]string `json:"bids"`
		Asks [][]string `json:"asks"`
	}
	if err := b.get(ctx, "/fapi/v1/depth?symbol="+coinToBinance(coin)+"&limit=100", &raw); err != nil {
		return Book{}, err
	}
	conv := func(levels [][]string) []Level {
		out := make([]Level, 0, len(levels))
		for _, l := range levels {
			if len(l) >= 2 {
				out = append(out, Level{Px: pf(l[0]), Sz: pf(l[1])})
			}
		}
		return out
	}
	return Book{Bids: conv(raw.Bids), Asks: conv(raw.Asks)}, nil
}

// Account is not publicly readable on Binance — it requires a signed, API-keyed
// request. This is the one place the Venue contract does not fit a CEX the way it
// fits Hyperliquid, where accounts are public on-chain. Rather than fake it, the
// adapter is honest about the boundary.
func (b *Binance) Account(ctx context.Context, address string) (Account, error) {
	return Account{}, errors.New("binance account reads require API keys (private); only Hyperliquid exposes public on-chain accounts")
}
