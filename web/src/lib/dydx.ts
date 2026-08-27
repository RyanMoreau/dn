// dYdX v4 public indexer — keyless, CORS-open (verified from the browser).
// Adds dYdX as a fourth funding venue alongside HL/Binance/Bybit.
// dYdX v4 funding is hourly, so annualize at 24*365 like Hyperliquid.
const BASE = "https://indexer.dydx.trade/v4";

// Map<coin, {fundingHourly, oracle, openInterest, volume24h}>
export async function getDydxMarkets() {
  const d = await fetch(`${BASE}/perpetualMarkets`).then((r) => {
    if (!r.ok) throw new Error(`dYdX ${r.status}`);
    return r.json();
  });
  const out = new Map();
  for (const [ticker, m] of Object.entries<any>(d.markets || {})) {
    if (m.status !== "ACTIVE") continue;
    const coin = ticker.replace(/-USD$/, "");
    const oracle = parseFloat(m.oraclePrice) || 0;
    out.set(coin, {
      coin,
      fundingHourly: parseFloat(m.nextFundingRate) || 0, // 1h rate, decimal
      oracle,
      openInterest: (parseFloat(m.openInterest) || 0) * oracle,
      volume24h: parseFloat(m.volume24H) || 0,
    });
  }
  return out;
}

// dYdX ticker for a Hyperliquid coin (kPEPE -> PEPE), best-effort.
export function dydxKey(coin: string) {
  return coin.replace(/^k(?=[A-Z])/, "").toUpperCase();
}
