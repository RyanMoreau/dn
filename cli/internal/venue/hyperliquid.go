package venue

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

const hlInfoURL = "https://api.hyperliquid.xyz/info"

// Hyperliquid is a read-only adapter over HL's public info API — keyless,
// no signing. (Trading/signing lives behind a separate authed path.)
type Hyperliquid struct {
	client *http.Client
}

func NewHyperliquid() *Hyperliquid {
	return &Hyperliquid{client: &http.Client{Timeout: 20 * time.Second}}
}

func (h *Hyperliquid) Name() string { return "Hyperliquid" }

func (h *Hyperliquid) post(ctx context.Context, reqBody any, out any) error {
	b, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("hyperliquid: marshal request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, hlInfoURL, bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf("hyperliquid: new request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := h.client.Do(req)
	if err != nil {
		return fmt.Errorf("hyperliquid: post: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("hyperliquid: status %d: %s", resp.StatusCode, string(data))
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("hyperliquid: decode: %w", err)
	}
	return nil
}

func pf(s string) float64 { f, _ := strconv.ParseFloat(s, 64); return f }

func (h *Hyperliquid) Markets(ctx context.Context) ([]Market, error) {
	var raw []json.RawMessage
	if err := h.post(ctx, map[string]string{"type": "metaAndAssetCtxs"}, &raw); err != nil {
		return nil, err
	}
	if len(raw) < 2 {
		return nil, errors.New("hyperliquid: unexpected metaAndAssetCtxs shape")
	}
	var meta struct {
		Universe []struct {
			Name        string `json:"name"`
			MaxLeverage int    `json:"maxLeverage"`
			IsDelisted  bool   `json:"isDelisted"`
		} `json:"universe"`
	}
	var ctxs []struct {
		Funding      string `json:"funding"`
		OpenInterest string `json:"openInterest"`
		PrevDayPx    string `json:"prevDayPx"`
		DayNtlVlm    string `json:"dayNtlVlm"`
		Premium      string `json:"premium"`
		OraclePx     string `json:"oraclePx"`
		MarkPx       string `json:"markPx"`
		MidPx        string `json:"midPx"`
	}
	if err := json.Unmarshal(raw[0], &meta); err != nil {
		return nil, fmt.Errorf("hyperliquid: decode meta: %w", err)
	}
	if err := json.Unmarshal(raw[1], &ctxs); err != nil {
		return nil, fmt.Errorf("hyperliquid: decode asset ctxs: %w", err)
	}
	out := make([]Market, 0, len(meta.Universe))
	for i, u := range meta.Universe {
		if i >= len(ctxs) || u.IsDelisted {
			continue
		}
		c := ctxs[i]
		mark := pf(c.MarkPx)
		if mark == 0 {
			continue
		}
		change := 0.0
		if prev := pf(c.PrevDayPx); prev != 0 {
			change = (mark - prev) / prev
		}
		out = append(out, Market{
			Coin:          u.Name,
			MaxLeverage:   u.MaxLeverage,
			Mark:          mark,
			Oracle:        pf(c.OraclePx),
			Premium:       pf(c.Premium),
			FundingHourly: pf(c.Funding),
			OpenInterest:  pf(c.OpenInterest) * mark,
			DayVolume:     pf(c.DayNtlVlm),
			Change24h:     change,
		})
	}
	return out, nil
}

func (h *Hyperliquid) Market(ctx context.Context, coin string) (Market, error) {
	ms, err := h.Markets(ctx)
	if err != nil {
		return Market{}, err
	}
	for _, m := range ms {
		if m.Coin == coin {
			return m, nil
		}
	}
	return Market{}, fmt.Errorf("market %q not found on Hyperliquid", coin)
}

func (h *Hyperliquid) FundingHistory(ctx context.Context, coin string, sinceMs int64) ([]FundingPoint, error) {
	if sinceMs == 0 {
		sinceMs = time.Now().Add(-30 * 24 * time.Hour).UnixMilli()
	}
	var raw []struct {
		Time        int64  `json:"time"`
		FundingRate string `json:"fundingRate"`
	}
	req := map[string]any{"type": "fundingHistory", "coin": coin, "startTime": sinceMs}
	if err := h.post(ctx, req, &raw); err != nil {
		return nil, err
	}
	out := make([]FundingPoint, len(raw))
	for i, r := range raw {
		out[i] = FundingPoint{Time: r.Time / 1000, Funding: pf(r.FundingRate)}
	}
	return out, nil
}

func (h *Hyperliquid) Book(ctx context.Context, coin string) (Book, error) {
	var b struct {
		Levels [][]struct {
			Px string `json:"px"`
			Sz string `json:"sz"`
		} `json:"levels"`
	}
	if err := h.post(ctx, map[string]string{"type": "l2Book", "coin": coin}, &b); err != nil {
		return Book{}, err
	}
	conv := func(in []struct {
		Px string `json:"px"`
		Sz string `json:"sz"`
	}) []Level {
		out := make([]Level, len(in))
		for i, l := range in {
			out[i] = Level{Px: pf(l.Px), Sz: pf(l.Sz)}
		}
		return out
	}
	var book Book
	if len(b.Levels) > 0 {
		book.Bids = conv(b.Levels[0])
	}
	if len(b.Levels) > 1 {
		book.Asks = conv(b.Levels[1])
	}
	return book, nil
}

func (h *Hyperliquid) Account(ctx context.Context, address string) (Account, error) {
	var s struct {
		MarginSummary struct {
			AccountValue string `json:"accountValue"`
			TotalNtlPos  string `json:"totalNtlPos"`
		} `json:"marginSummary"`
		Withdrawable   string `json:"withdrawable"`
		AssetPositions []struct {
			Position struct {
				Coin          string `json:"coin"`
				Szi           string `json:"szi"`
				EntryPx       string `json:"entryPx"`
				PositionValue string `json:"positionValue"`
				UnrealizedPnl string `json:"unrealizedPnl"`
				LiquidationPx string `json:"liquidationPx"`
				Leverage      struct {
					Value float64 `json:"value"`
				} `json:"leverage"`
			} `json:"position"`
		} `json:"assetPositions"`
	}
	if err := h.post(ctx, map[string]string{"type": "clearinghouseState", "user": address}, &s); err != nil {
		return Account{}, err
	}
	acct := Account{
		Value:        pf(s.MarginSummary.AccountValue),
		Notional:     pf(s.MarginSummary.TotalNtlPos),
		Withdrawable: pf(s.Withdrawable),
	}
	for _, ap := range s.AssetPositions {
		p := ap.Position
		acct.Positions = append(acct.Positions, Position{
			Coin:          p.Coin,
			Size:          pf(p.Szi),
			EntryPx:       pf(p.EntryPx),
			Notional:      pf(p.PositionValue),
			UnrealizedPnl: pf(p.UnrealizedPnl),
			LiquidationPx: pf(p.LiquidationPx),
			Leverage:      p.Leverage.Value,
		})
	}
	return acct, nil
}
