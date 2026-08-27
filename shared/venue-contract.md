# Venue contract

The one idea both clients share. The web terminal (`web/`) and the Go CLI
(`cli/`) each talk to exchanges through a single **Venue** adapter. Everything
above the adapter — ranking funding, walking books, sizing a carry — is written
against this contract, not against any one exchange's JSON. Add a venue by
implementing the read half; nothing above it changes.

This is the correction to the old bot, where each command spoke ccxt directly
and swapping FTX for Binance meant editing every command. Here the surface is
small and named, so a second venue is an adapter, not a rewrite.

## Read surface (keyless, public data)

Every venue must answer these. All are read-only and need no credentials — the
whole terminal, and every CLI command except an armed `harvest --live`, runs on
public endpoints.

| Method            | Returns                                   | Used by                        |
|-------------------|-------------------------------------------|--------------------------------|
| `name`            | venue label                               | headers, provenance            |
| `markets`         | every perp: mark, funding/hr, OI, volume  | board, watch, market finder    |
| `market(coin)`    | one market                                | spread, size, harvest          |
| `fundingHistory`  | hourly funding points                     | trailing windows, stability    |
| `book(coin)`      | L2 bids/asks                              | size, absorption, harvest legs |
| `account(addr)`   | value + open positions (any address)      | positions                      |

### Shared types

- **Market** — `coin, mark, oracle, premium, fundingHourly, openInterest, dayVolume, change24h, maxLeverage`. Funding is stored **hourly** (Hyperliquid's native cadence); annualize with `× 24 × 365 × 100`.
- **Book** — `bids[], asks[]` of `{ px, sz }`, plus a `mid`.
- **Position** — `coin, size, entryPx, notional, unrealizedPnl, leverage, liquidationPx`; sign of `size` gives the side.
- **Account** — `value, notional, withdrawable, positions[]`.
- **FundingPoint** — `time, funding` (hourly).

## Write surface (keyed, deliberately unimplemented)

`place(order)` is the write half. It is **not** built in this repo. Execution is
the one thing that can't be exercised without risking real money, so it's left
as a marked extension point:

- Keys come from the environment (`DN_PRIVATE_KEY`), never a flag, never a
  literal in source, never a checked-in file.
- `harvest` is dry-run by default and prints the full plan; `--live` only
  reaches for the env key and refuses if it's absent.
- A real implementation lives behind this method per venue, so the planning and
  sizing code above never learns how any exchange signs an order.

## Why keyless reads scale

Both clients hit the venue's public API directly from the caller's own IP — the
browser from the visitor's machine, the CLI from your terminal. There is no
shared backend proxy, so rate limits are per-caller, not a single choke point.
That's what lets the web terminal ship as static files on a CDN and still poll
live data for every visitor.
