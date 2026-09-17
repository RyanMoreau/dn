# dn — the Monnbot CLI

A delta-neutral funding terminal for the terminal. Reads Hyperliquid's public
API (no keys), ranks markets by funding, walks live order books, and plans the
delta-neutral carry — which side to take, what it fills at, what it earns net of
fees. Styled with [Charm](https://charm.sh) (Lipgloss + Bubble Tea).

This is the old FTX/Binance ccxt bot, rebuilt around a single
[venue adapter](../shared/venue-contract.md) with the funding math pulled into a
tested package instead of tangled into the command files.

## Install

```
go build -o dn .
./dn --help
```

## Commands

| Command                     | What it does                                                        |
|-----------------------------|---------------------------------------------------------------------|
| `dn board`                  | Every market ranked by annualized funding. `--top`, `--min-vol`.    |
| `dn watch`                  | Live board that refreshes in place (Bubble Tea). `q` quits.         |
| `dn spread <coin>`          | Funding, trend, stability, and the carry setup for one coin.        |
| `dn size <coin> <usd>`      | Can the book absorb your size? Walks the depth. `--side buy\|sell`. |
| `dn positions <address>`    | Read any account's open positions — read-only, no keys.             |
| `dn harvest <coin> <usd>`   | Plan a delta-neutral carry. Dry-run by default.                     |
| `dn copilot <address>`      | Read a wallet and raise what's useful. `--demo` for an offline run. |
| `dn scan`                   | Rank every coin by cross-venue funding spread — find the fattest carries. `--min-vol`, `--max-apr`. |
| `dn venues <coin>`          | One coin's funding across Hyperliquid + Binance + Bybit, and the cross-venue carry. |
| `dn mcp`                    | Serve the read-only tools over MCP (stdio) for a watching agent.    |

```
dn board --top 15 --min-vol 1000000
dn spread ETH --size 50000
dn size BTC 250000 --side buy
dn harvest ETH 100000
dn copilot 0x…            # or: dn copilot --demo
```

## Copilot

`copilot` is the read-only wallet analyst. Hand it an address and it walks the
account through the same venue adapter every other command uses — positions, the
funding board, per-coin funding history, the book for any idle cash — narrating
each read as it goes, then raises what's useful in plain English: which legs
**collect** funding, which **pay**, what just **flipped** sign, what's sitting
near **liquidation**, and where idle cash could earn. It ranks findings
alert-first and places nothing.

The judgment is a pure, unit-tested analyzer (`internal/copilot`) over real live
data — **not a model call**. It runs offline and the same inputs always produce
the same findings. `dn copilot --demo` plays a canned wallet with no network —
the analyzer still runs for real on it, so nothing is scripted. There is no LLM
in this tool by design; if you want natural-language synthesis on top, pipe the
structured output (e.g. from `dn mcp`) into a model you run yourself — a local
Llama, whatever. That's a choice you make, not a dependency of `dn`.

## MCP — the always-on watcher

`dn mcp` serves the read-only half over MCP (stdio) so an agent can watch a
wallet on a schedule and raise de-risk actions before a leg gets into trouble.
The edge in a funding carry isn't the signal — everyone sees the same board — it's
staying neutral through flips and moves and de-risking cheaply. This is that
watcher, and only that: **read, assess, plan. No keys, no order placement.**
Execution stays the gated `harvest --live` extension point; the agent notices
and tells you, it doesn't trade.

Tools:

| Tool | What it returns |
|---|---|
| `get_positions`       | a wallet's open perp book + account value |
| `get_board`           | markets ranked by funding (`min_vol`, `top`) |
| `get_funding_history` | 4h/24h/7d trailing funding + stability for one coin |
| `assess_risk`         | per-leg distance-to-liq, funding P&L, flip status, and an overall `OK`/`WATCH`/`DERISK` level |
| `plan_derisk`         | the ordered de-risk ladder (add margin → flatten a flipped leg → emergency-close near liq), dry-run |

`assess_risk` reads one Hyperliquid account's *perp* legs — it can't see spot or
other-venue hedges, so it never claims to know your true net delta. It watches
what a single account actually reveals: how close each leg is to liquidation,
whether funding turned against it, and the leverage carrying it.

Wire it to an agent (stdio):

```bash
claude mcp add dn -- /absolute/path/to/dn mcp
# smoke-test offline, no network, canned wallet:
dn mcp --demo
```

Run it always-on with a scheduled agent (cron): every few minutes call
`assess_risk`, and if the overall level is `WATCH`/`DERISK`, call `plan_derisk`
and push an alert. Example crontab entry:

```cron
*/5 * * * * claude -p 'Call assess_risk for 0xYOURWALLET. If overall is WATCH or DERISK, call plan_derisk and send me the plan; otherwise stay silent.' --mcp-config /path/to/dn.mcp.json
```

Keeping per-leg leverage low and a margin buffer on the venue is what makes the
`add_margin` step enough most of the time — the agent is the thing that catches
the case where it isn't.

## Cross-venue — the contract, proven

`dn scan` ranks **every** coin by its cross-venue funding spread across
**Hyperliquid, Binance, and Bybit** — the fattest delta-neutral carries the three
books are offering, floated to the top. Both legs are volume-filtered and a
`--max-apr` sanity cap drops transient new-listing squeezes, so what's left is
liquid and holdable. `dn venues <coin>` then drills into any row: the per-venue
funding and the exact pair — short the venue paying the most, long the one paying
the least, stay flat on price, collect the difference. All read-only, no keys.

This is where the Venue contract earns its keep. Hyperliquid was the first
implementation; Binance and Bybit are one file each (`internal/venue/binance.go`,
`bybit.go`) — no rewrite, exactly as the [contract](../shared/venue-contract.md)
promised. A compile-time assertion (`internal/venue/venue_contract_test.go`)
fails the build if any adapter drifts from the interface.

The one real seam the exercise exposed: the venues fund on **different clocks** —
Hyperliquid hourly, the CEXes every 8h — so each adapter normalizes its rate to
per-hour before `FundingAPR` annualizes it, or the comparison would be 8x wrong.
And the contract's honest limit: `Account()` is public on Hyperliquid (on-chain)
but private on a CEX, so the Binance/Bybit adapters return an error there rather
than fake it.

## Direction is the whole game

Positive funding pays shorts; negative pays longs. Getting it backwards is the
expensive mistake, so the profitable side is a single named, tested function
(`basis.HarvestSide`) and every view colors it — green for the side you take,
red for the side that pays. On a `+11%` market `harvest` shorts the perp; on a
`-332%` market it flips to long. Nothing here says "do this trade" — it's a
read-only planner, not advice.

## Safety

- **Read-only by default.** Every command except an armed `harvest --live` uses
  only public endpoints.
- **No keys in code.** Live execution reads `DN_PRIVATE_KEY` from the
  environment and refuses if it's missing — never a flag, never a literal.
- **Execution is a marked extension point.** Order signing/placement (the venue
  adapter's write half) is intentionally not wired: it can't be tested without
  risking funds. `harvest --live` reads the env key and stops there.

## Tests

The math that decides how much money to deploy is isolated and covered:

```
go test ./...
```

`internal/basis` — annualization, book absorption, trailing windows, stability,
fee break-even, and harvest-side direction. In the old bot this logic lived
inside command files and was never tested.

## Layout

```
cmd/            cobra commands (board, watch, spread, size, positions, harvest)
internal/venue  the Venue adapter — Hyperliquid, Binance, Bybit implementations
internal/basis  funding math, pure + unit-tested
internal/style  Lipgloss palette + formatters (mirrors the web terminal)
```
