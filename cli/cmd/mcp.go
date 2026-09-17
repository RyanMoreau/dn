package cmd

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/RyanMoreau/dn/cli/internal/basis"
	"github.com/RyanMoreau/dn/cli/internal/copilot"
	"github.com/RyanMoreau/dn/cli/internal/venue"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/spf13/cobra"
)

// validAddress checks an EVM-style 0x address before it reaches Account(), so a
// typo doesn't come back as a valid-looking report for a wallet that isn't real.
func validAddress(addr string) (string, error) {
	a := strings.TrimSpace(addr)
	if len(a) != 42 || !strings.HasPrefix(a, "0x") {
		return "", fmt.Errorf("invalid address %q: expected a 0x-prefixed 42-character hex address", addr)
	}
	for _, c := range a[2:] {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return "", fmt.Errorf("invalid address %q: contains a non-hex character", addr)
		}
	}
	return a, nil
}

// mcp exposes the read-only terminal as an MCP server over stdio, so an
// always-on agent can watch a wallet and raise de-risk actions on a schedule.
// It is the watcher half of the "agent on a box" idea — read + assess + plan,
// no write half. There is no order placement here and no key is read: execution
// stays the deliberately-unwired extension point (`harvest --live`). The agent's
// job is to notice and tell you, not to trade.

var mcpDemo bool

var mcpCmd = &cobra.Command{
	Use:   "mcp",
	Short: "Serve the read-only terminal as an MCP server (stdio) for a watching agent",
	Long: "Serve dn's read-only tools over MCP (stdio) so an agent can watch a\n" +
		"wallet on a schedule and raise de-risk actions. Read-only: no keys, no\n" +
		"order placement. Tools: get_positions, get_board, get_funding_history,\n" +
		"assess_risk, plan_derisk.\n\n" +
		"  dn mcp            serve against live Hyperliquid\n" +
		"  dn mcp --demo     serve the canned demo wallet (offline, for testing)",
	RunE: func(cmd *cobra.Command, args []string) error {
		var v venue.Venue = venue.NewHyperliquid()
		if mcpDemo {
			v = copilot.DemoVenue{}
		}
		return serveMCP(v)
	},
}

func serveMCP(v venue.Venue) error {
	s := server.NewMCPServer("dn", "0.1.0")

	s.AddTool(mcp.NewTool("get_positions",
		mcp.WithDescription("Read a wallet's open perp positions and account value (read-only)."),
		mcp.WithString("address", mcp.Required(), mcp.Description("Wallet address, 0x…")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		addr, err := req.RequireString("address")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		addr, err = validAddress(addr)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		acct, err := v.Account(ctx, addr)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return jsonResult(acct)
	})

	s.AddTool(mcp.NewTool("get_board",
		mcp.WithDescription("The funding board: every market ranked by annualized funding. Positive funding pays shorts, negative pays longs."),
		mcp.WithNumber("min_vol", mcp.Description("Minimum 24h USD volume to include (default 0).")),
		mcp.WithNumber("top", mcp.Description("Return only the top N by |funding| (default all).")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		minVol := req.GetFloat("min_vol", 0)
		top := req.GetInt("top", 0)
		ms, err := v.Markets(ctx)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		out := ms[:0:0]
		for _, m := range ms {
			if m.DayVolume >= minVol {
				out = append(out, m)
			}
		}
		slices.SortFunc(out, func(a, b venue.Market) int {
			return cmp.Compare(math.Abs(b.FundingAPR()), math.Abs(a.FundingAPR()))
		})
		if top > 0 && len(out) > top {
			out = out[:top]
		}
		return jsonResult(boardView(out))
	})

	s.AddTool(mcp.NewTool("get_funding_history",
		mcp.WithDescription("Trailing funding for one coin: 4h/24h/7d averages plus %-positive and stability, to see if a carry is rising, fading, or flipping."),
		mcp.WithString("coin", mcp.Required(), mcp.Description("Coin symbol, e.g. ETH")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		coin, err := req.RequireString("coin")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		h, err := v.FundingHistory(ctx, coin, 0)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return jsonResult(historyView(coin, h))
	})

	riskHandler := func(actionsOnly bool) server.ToolHandlerFunc {
		return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			addr, err := req.RequireString("address")
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			addr, err = validAddress(addr)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			th := copilot.DefaultThresholds()
			th.Fee = req.GetFloat("fee", th.Fee)
			th.WatchLiqPct = req.GetFloat("watch_liq_pct", th.WatchLiqPct)
			th.DeriskLiqPct = req.GetFloat("derisk_liq_pct", th.DeriskLiqPct)
			if th.Fee < 0 || th.WatchLiqPct < 0 || th.DeriskLiqPct < 0 {
				return mcp.NewToolResultError("fee, watch_liq_pct, and derisk_liq_pct must be non-negative"), nil
			}
			if th.DeriskLiqPct > th.WatchLiqPct {
				return mcp.NewToolResultError(fmt.Sprintf("derisk_liq_pct (%.1f) must be ≤ watch_liq_pct (%.1f): derisk is the tighter, more-urgent band", th.DeriskLiqPct, th.WatchLiqPct)), nil
			}

			report, err := gatherRisk(ctx, v, addr, th)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			if actionsOnly {
				return jsonResult(map[string]any{
					"address": report.Address,
					"overall": report.OverallStr,
					"actions": report.Actions,
				})
			}
			return jsonResult(report)
		}
	}

	s.AddTool(mcp.NewTool("assess_risk",
		mcp.WithDescription("Assess a wallet's per-leg risk: distance-to-liquidation, leverage, funding P&L, whether funding flipped against a leg, and an overall OK/WATCH/DERISK level. This is what a watching agent thresholds on each tick."),
		mcp.WithString("address", mcp.Required(), mcp.Description("Wallet address, 0x…")),
		mcp.WithNumber("fee", mcp.Description("Taker fee per leg, for break-even (default 0.00035).")),
		mcp.WithNumber("watch_liq_pct", mcp.Description("Distance-to-liq %% that flags WATCH (default 12).")),
		mcp.WithNumber("derisk_liq_pct", mcp.Description("Distance-to-liq %% that flags DERISK (default 5).")),
	), riskHandler(false))

	s.AddTool(mcp.NewTool("plan_derisk",
		mcp.WithDescription("Return only the ordered de-risk plan for a wallet (cheapest, most-reversible step first: add margin, flatten a flipped leg, emergency-close near liquidation). Dry-run — it proposes, it does not place orders."),
		mcp.WithString("address", mcp.Required(), mcp.Description("Wallet address, 0x…")),
		mcp.WithNumber("fee", mcp.Description("Taker fee per leg (default 0.00035).")),
		mcp.WithNumber("watch_liq_pct", mcp.Description("Distance-to-liq %% that flags WATCH (default 12).")),
		mcp.WithNumber("derisk_liq_pct", mcp.Description("Distance-to-liq %% that flags DERISK (default 5).")),
	), riskHandler(true))

	return server.ServeStdio(s)
}

// gatherRisk fetches the account, board, and per-held-coin funding history, then
// runs the pure risk assessor — the same path the CLI would use.
func gatherRisk(ctx context.Context, v venue.Venue, address string, th copilot.Thresholds) (copilot.RiskReport, error) {
	acct, err := v.Account(ctx, address)
	if err != nil {
		return copilot.RiskReport{}, err
	}
	board, err := v.Markets(ctx)
	if err != nil {
		return copilot.RiskReport{}, err
	}
	markets := make(map[string]venue.Market, len(board))
	for _, m := range board {
		markets[m.Coin] = m
	}
	hist := map[string][]venue.FundingPoint{}
	seen := map[string]bool{}
	for _, p := range acct.Positions {
		if seen[p.Coin] {
			continue
		}
		seen[p.Coin] = true
		if h, e := v.FundingHistory(ctx, p.Coin, 0); e == nil {
			hist[p.Coin] = h
		}
	}
	return copilot.AssessRisk(address, acct, markets, hist, th), nil
}

// --- lean JSON views (the raw structs carry terminal-only fields) ---

type marketRow struct {
	Coin        string  `json:"coin"`
	Mark        float64 `json:"mark"`
	FundingAPR  float64 `json:"funding_apr_pct"`
	Pays        string  `json:"pays"`
	DayVolume   float64 `json:"day_volume_usd"`
	MaxLeverage int     `json:"max_leverage"`
}

func boardView(ms []venue.Market) []marketRow {
	rows := make([]marketRow, len(ms))
	for i, m := range ms {
		pays := "shorts"
		if m.FundingHourly < 0 {
			pays = "longs"
		}
		rows[i] = marketRow{m.Coin, m.Mark, m.FundingAPR(), pays, m.DayVolume, m.MaxLeverage}
	}
	return rows
}

func historyView(coin string, h []venue.FundingPoint) map[string]any {
	w := basis.FundingWindows(h)
	st := basis.FundingStats(h)
	return map[string]any{
		"coin":           coin,
		"apr_4h_pct":     w.H4,
		"apr_24h_pct":    w.H24,
		"apr_7d_pct":     w.D7,
		"mean_apr_pct":   st.MeanAPR,
		"pct_positive":   st.PosPct,
		"stability_0to1": st.Stability,
		"observations":   st.N,
	}
}

func jsonResult(v any) (*mcp.CallToolResult, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("marshal: %v", err)), nil
	}
	return mcp.NewToolResultText(string(b)), nil
}

func init() {
	mcpCmd.Flags().BoolVar(&mcpDemo, "demo", false, "serve the canned demo wallet offline (for testing the MCP)")
	rootCmd.AddCommand(mcpCmd)
}
