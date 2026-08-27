// Hyperliquid public API client. No auth, no keys, CORS-open — every call
// here is safe to run from the browser. This is the whole "backend."
//
// Docs: https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api
import type {
  Market,
  FundingPoint,
  Candle,
  Book,
  Account,
  LeanPosition,
  FundingPayment,
} from "../types";

const INFO = "https://api.hyperliquid.xyz/info";

async function info(body: unknown): Promise<any> {
  const res = await fetch(INFO, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (!res.ok) throw new Error(`Hyperliquid ${res.status}: ${await res.text()}`);
  return res.json();
}

// --- Markets --------------------------------------------------------------
// metaAndAssetCtxs -> [meta, ctxs]. meta.universe[i] pairs with ctxs[i].
// Returns one flat row per perp with everything the grid needs.
export async function getMarkets(): Promise<Market[]> {
  const [meta, ctxs] = await info({ type: "metaAndAssetCtxs" });
  return meta.universe
    .map((u, i) => {
      const c = ctxs[i] || {};
      const mark = num(c.markPx);
      const oracle = num(c.oraclePx);
      const prev = num(c.prevDayPx);
      return {
        coin: u.name,
        maxLeverage: u.maxLeverage,
        mark,
        oracle,
        mid: num(c.midPx),
        // premium = (mark - oracle) / oracle, HL already ships it as a ratio
        premium: num(c.premium),
        // funding is the hourly rate as a decimal (e.g. 0.0000125 = 0.00125%/hr)
        funding: num(c.funding),
        openInterest: num(c.openInterest) * mark, // OI in USD notional
        dayVolume: num(c.dayNtlVlm),
        change24h: prev ? (mark - prev) / prev : 0,
        isDelisted: u.isDelisted === true,
      };
    })
    .filter((m) => !m.isDelisted && m.mark > 0);
}

// --- Funding history (real time-series, no backend needed) ----------------
export async function getFundingHistory(coin: string, startTime?: number): Promise<FundingPoint[]> {
  const start = startTime ?? Date.now() - 30 * 24 * 60 * 60 * 1000; // 30d
  const rows = await info({ type: "fundingHistory", coin, startTime: start });
  return rows.map((r) => ({
    time: Math.floor(r.time / 1000),
    funding: num(r.fundingRate),
    premium: num(r.premium),
  }));
}

// --- Candles for the price chart -----------------------------------------
export async function getCandles(coin: string, interval = "1h", lookbackMs = 7 * 864e5): Promise<Candle[]> {
  const end = Date.now();
  const rows = await info({
    type: "candleSnapshot",
    req: { coin, interval, startTime: end - lookbackMs, endTime: end },
  });
  return rows.map((k) => ({
    time: Math.floor(k.t / 1000),
    open: num(k.o),
    high: num(k.h),
    low: num(k.l),
    close: num(k.c),
    value: num(k.c),
  }));
}

// --- Cross-venue predicted funding (HL + Binance + Bybit, per coin) -------
// Returns a Map<coin, [[venue, {fundingRate, nextFundingTime, fundingIntervalHours}]]>
export async function getPredictedFundings(): Promise<Map<string, any>> {
  const rows = await info({ type: "predictedFundings" });
  return new Map(rows);
}

// --- Order book snapshot --------------------------------------------------
export async function getBook(coin: string): Promise<Book> {
  const b = await info({ type: "l2Book", coin });
  const [bids, asks] = b.levels || [[], []];
  const lvl = (l) => ({ px: num(l.px), sz: num(l.sz), n: l.n });
  return { bids: bids.map(lvl), asks: asks.map(lvl) };
}

// --- Read ANY account by address (public on-chain state, no auth) ---------
export async function getAccount(address: string): Promise<Account> {
  const [perp, spot] = await Promise.all([
    info({ type: "clearinghouseState", user: address }),
    info({ type: "spotClearinghouseState", user: address }).catch(() => null),
  ]);
  const positions = (perp.assetPositions || []).map((p) => {
    const pos = p.position;
    return {
      coin: pos.coin,
      size: num(pos.szi),
      side: num(pos.szi) >= 0 ? "long" : "short",
      entryPx: num(pos.entryPx),
      notional: num(pos.positionValue),
      unrealizedPnl: num(pos.unrealizedPnl),
      returnOnEquity: num(pos.returnOnEquity),
      leverage: pos.leverage?.value ?? null,
      liquidationPx: num(pos.liquidationPx),
      fundingSincePaid: num(pos.cumFunding?.sinceOpen),
    };
  });
  const m = perp.marginSummary || {};
  return {
    accountValue: num(m.accountValue),
    totalNotional: num(m.totalNtlPos),
    totalMarginUsed: num(m.totalMarginUsed),
    withdrawable: num(perp.withdrawable),
    positions,
    spotBalances: (spot?.balances || []).map((b) => ({
      coin: b.coin,
      total: num(b.total),
    })),
  };
}

// Lean perp-positions read (one call) — for aggregating many wallets at once.
export async function getPerpPositions(address: string): Promise<LeanPosition[]> {
  const s = await info({ type: "clearinghouseState", user: address });
  return (s.assetPositions || []).map((p) => {
    const size = num(p.position.szi);
    return { coin: p.position.coin, side: size >= 0 ? "long" : "short", notional: num(p.position.positionValue) };
  });
}

// Recent funding payments received/paid by an address.
export async function getUserFunding(address: string, startTime?: number): Promise<FundingPayment[]> {
  const start = startTime ?? Date.now() - 30 * 864e5;
  const rows = await info({
    type: "userFunding",
    user: address,
    startTime: start,
  });
  return rows.map((r) => ({
    time: Math.floor(r.time / 1000),
    coin: r.delta.coin,
    usdc: num(r.delta.usdc),
    rate: num(r.delta.fundingRate),
  }));
}

function num(v: any): number {
  const n = parseFloat(v);
  return Number.isFinite(n) ? n : 0;
}
