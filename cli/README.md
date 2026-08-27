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

```
dn board --top 15 --min-vol 1000000
dn spread ETH --size 50000
dn size BTC 250000 --side buy
dn harvest ETH 100000
```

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
internal/venue  the Venue adapter — Hyperliquid implementation
internal/basis  funding math, pure + unit-tested
internal/style  Lipgloss palette + formatters (mirrors the web terminal)
```
