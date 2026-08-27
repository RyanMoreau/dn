# dn — Monnbot

Delta-neutral funding tooling for on-chain perps. A revival of the old
FTX/Binance funding-arb bot, pointed at [Hyperliquid](https://hyperliquid.xyz)
and rebuilt around a single [venue adapter](shared/venue-contract.md) so a
second exchange is an adapter, not a rewrite.

Two clients, one contract, no keys for anything read-only:

```
web/      Live funding terminal — Vite + React, static, deploys to the edge.
cli/      dn — the terminal terminal. Go + Charm. board / watch / spread /
          size / positions / harvest.
shared/   The Venue contract both clients implement against.
```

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
gated, env-key-only, deliberately-unimplemented extension point.

## Not financial advice

A read-only planner. It shows what markets are paying and whether your size
fits — it never tells you to place a trade.
