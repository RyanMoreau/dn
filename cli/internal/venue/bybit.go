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

// Bybit is a read-only adapter over Bybit v5's public market endpoints — keyless,
// no signing. Third implementation of the Venue contract; like Binance, it's one
// file. Bybit is the friendliest of the three on the funding-interval seam: its
// ticker reports fundingIntervalHour directly, so FundingHourly is normalized
// against the venue's own stated interval rather than an assumption. Account()
// has the same boundary as Binance — private, needs API keys.
type Bybit struct {
	client *http.Client
}

func NewBybit() *Bybit {
	return &Bybit{client: &http.Client{Timeout: 20 * time.Second}}
}

func (b *Bybit) Name() string { return "Bybit" }

const bybitBase = "https://api.bybit.com"

// bybitDefaultFundingHours is the fallback interval when the ticker omits it.
const bybitDefaultFundingHours = 8

func coinToBybit(coin string) string { return strings.ToUpper(coin) + "USDT" }

type bybitTicker struct {
	Symbol              string `json:"symbol"`
	MarkPrice           string `json:"markPrice"`
	IndexPrice          string `json:"indexPrice"`
	FundingRate         string `json:"fundingRate"`
	FundingIntervalHour any    `json:"fundingIntervalHour"` // string on tickers, absent elsewhere
	Turnover24h         string `json:"turnover24h"`
	Price24hPcnt        string `json:"price24hPcnt"`
	OpenInterestValue   string `json:"openInterestValue"`
}

type bybitResult struct {
	RetCode int    `json:"retCode"`
	RetMsg  string `json:"retMsg"`
	Result  struct {
		List []bybitTicker `json:"list"`
	} `json:"result"`
}

func (b *Bybit) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, bybitBase+path, nil)
	if err != nil {
		return fmt.Errorf("bybit: new request: %w", err)
	}
	resp, err := b.client.Do(req)
	if err != nil {
		return fmt.Errorf("bybit: get %s: %w", path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("bybit: status %d: %s", resp.StatusCode, string(data))
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("bybit: decode: %w", err)
	}
	return nil
}

// fundingHours reads the ticker's stated interval, defaulting when absent.
func fundingHours(v any) float64 {
	if s, ok := v.(string); ok {
		if h := pf(s); h > 0 {
			return h
		}
	}
	return bybitDefaultFundingHours
}

func (b *Bybit) marketFrom(t bybitTicker) Market {
	mark := pf(t.MarkPrice)
	index := pf(t.IndexPrice)
	premium := 0.0
	if index != 0 {
		premium = (mark - index) / index
	}
	return Market{
		Coin:          coinFromUSDT(t.Symbol),
		Mark:          mark,
		Oracle:        index,
		Premium:       premium,
		FundingHourly: pf(t.FundingRate) / fundingHours(t.FundingIntervalHour),
		OpenInterest:  pf(t.OpenInterestValue),
		DayVolume:     pf(t.Turnover24h),
		Change24h:     pf(t.Price24hPcnt),
	}
}

func (b *Bybit) Markets(ctx context.Context) ([]Market, error) {
	var res bybitResult
	if err := b.get(ctx, "/v5/market/tickers?category=linear", &res); err != nil {
		return nil, err
	}
	if res.RetCode != 0 {
		return nil, fmt.Errorf("bybit: %s", res.RetMsg)
	}
	out := make([]Market, 0, len(res.Result.List))
	for _, t := range res.Result.List {
		if coinFromUSDT(t.Symbol) == "" || pf(t.MarkPrice) == 0 {
			continue
		}
		out = append(out, b.marketFrom(t))
	}
	return out, nil
}

func (b *Bybit) Market(ctx context.Context, coin string) (Market, error) {
	var res bybitResult
	if err := b.get(ctx, "/v5/market/tickers?category=linear&symbol="+coinToBybit(coin), &res); err != nil {
		return Market{}, err
	}
	if res.RetCode != 0 || len(res.Result.List) == 0 {
		return Market{}, fmt.Errorf("market %q not found on Bybit", coin)
	}
	return b.marketFrom(res.Result.List[0]), nil
}

func (b *Bybit) FundingHistory(ctx context.Context, coin string, sinceMs int64) ([]FundingPoint, error) {
	var res struct {
		RetCode int `json:"retCode"`
		Result  struct {
			List []struct {
				FundingRate          string `json:"fundingRate"`
				FundingRateTimestamp string `json:"fundingRateTimestamp"`
			} `json:"list"`
		} `json:"result"`
	}
	url := "/v5/market/funding/history?category=linear&limit=200&symbol=" + coinToBybit(coin)
	if err := b.get(ctx, url, &res); err != nil {
		return nil, err
	}
	out := make([]FundingPoint, 0, len(res.Result.List))
	for _, r := range res.Result.List {
		// funding/history omits the interval; normalize per-hour on the default
		// (documented approximation, matching the Binance adapter).
		out = append(out, FundingPoint{
			Time:    int64(pf(r.FundingRateTimestamp) / 1000),
			Funding: pf(r.FundingRate) / bybitDefaultFundingHours,
		})
	}
	// Bybit returns newest-first; reverse to ascending like the other adapters.
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, nil
}

func (b *Bybit) Book(ctx context.Context, coin string) (Book, error) {
	var res struct {
		Result struct {
			Bids [][]string `json:"b"`
			Asks [][]string `json:"a"`
		} `json:"result"`
	}
	if err := b.get(ctx, "/v5/market/orderbook?category=linear&limit=50&symbol="+coinToBybit(coin), &res); err != nil {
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
	return Book{Bids: conv(res.Result.Bids), Asks: conv(res.Result.Asks)}, nil
}

// Account is private on Bybit — same boundary as Binance. See Binance.Account.
func (b *Bybit) Account(ctx context.Context, address string) (Account, error) {
	return Account{}, errors.New("bybit account reads require API keys (private); only Hyperliquid exposes public on-chain accounts")
}
