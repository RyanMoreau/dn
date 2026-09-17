# dn — Monnbot

Delta-neutral funding tooling for on-chain perps. A revival of
[Monnbot](https://github.com/RyanMoreau/monnbot), the FTX/Binance funding-arb
bot I open-sourced in 2023, pointed at [Hyperliquid](https://hyperliquid.xyz)
and rebuilt around a single [venue adapter](shared/venue-contract.md) so a
second exchange is an adapter, not a rewrite — Hyperliquid, Binance, and Bybit
each a single file behind one contract, with `dn venues` reading all three.

Two clients, one contract, no keys for anything read-only:

```
web/      Live funding terminal — Vite + React, static, deploys to the edge.
cli/      dn — the terminal terminal. Go + Charm. board / watch / spread /
          size / positions / harvest / copilot / venues.
shared/   The Venue contract both clients implement against.
```

## The story

The first version of this was a funding-arb bot on FTX. When FTX died it took the
bot with it — not because the strategy stopped working, but because the exchange
_was_ the bot: the API calls, the order types, the account model, the funding
math were all tangled into one exchange's SDK. There was nothing left to point at
a new venue.

`dn` is the rebuild, and the whole rebuild is one idea: an exchange is an
implementation of a [Venue contract](shared/venue-contract.md), not the program
itself. Reads power the terminal; a signed write half would power the bot. Adding
Hyperliquid was a single file. Adding a second exchange is a single file. No
venue can take the tool down with it again.

The other lesson from the old bot: the math that decides how much money to deploy
— annualization, book absorption, break-even, which side collects — used to live
tangled inside command handlers and was never tested. Here it's pulled into a
pure `basis` package with unit tests, and `copilot` is built the same way: a
tested analyzer that reasons over a wallet, with the UI as a thin narrator on
top.

## What it does

Funding-rate carry: hold a perp against an equal, opposite hedge so you're flat
on price and collect (or pay) funding every hour. Positive funding pays shorts,
negative pays longs — get the direction backwards and the "safe" trade bleeds.
Both clients rank markets by annualized funding, walk the live order book to
check your size actually fills, and lay out the delta-neutral setup with the
correct side colored so you don't fat-finger it.

Everything read-only runs on Hyperliquid's public API, hit directly from the
caller's IP — so the web app ships as static files and still polls live data per
visitor, and the CLI needs no account to read the whole market.

## web/

```
cd web && npm install && npm run dev
```

Static funding terminal: sortable funding board, per-coin carry breakdown with
trailing windows and a live-sign-aware quality score, a size calculator that
walks the book, cross-venue funding (Hyperliquid + Binance + Bybit), and a
top-100 wallet browser. No backend, no keys, no wallet connect required to read.

## cli/

```
cd cli && go build -o dn . && ./dn board
```

See [cli/README.md](cli/README.md). Dry-run by default; live execution is a
gated, env-key-only, deliberately-unimplemented extension point. `dn copilot`
reads any wallet and raises what's useful — which legs collect funding, which
pay, what flipped, what's near liquidation, where idle cash could earn — as a
pure, tested analyzer over the same adapter (`dn copilot --demo` runs it
offline). Deterministic, no model, no keys — bring your own synthesizer if you
want prose. Not advice.

## Archived predecessor

The original Monnbot (2023) was the live-trading version — an OCLIF CLI that
placed the trades, plus a dashboard and a server running Discord funding alerts.
It died with FTX. Open-sourced then, still up:

- [monnbot](https://github.com/RyanMoreau/monnbot) — the original trading CLI
- [monnbot-server](https://github.com/RyanMoreau/monnbot-server) — Discord alerts + spread capture
- [monnbot-dashboard](https://github.com/RyanMoreau/monnbot-dashboard) — the funding/spread terminal

`dn` keeps the analysis and drops the execution: a tested `basis` package, one
venue contract, and no way for a single exchange to take it down again.

## Not financial advice

A read-only planner. It shows what markets are paying and whether your size
fits — it never tells you to place a trade.
