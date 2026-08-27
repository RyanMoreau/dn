// Resolve a Hyperliquid ticker to its project links via CoinGecko's public
// (keyless, CORS-open) API. Two calls — /search then /coins/{id} — cached in
// localStorage so repeat views are free and we stay under the rate limit.
const BASE = "https://api.coingecko.com/api/v3";
const mem = new Map();

// kPEPE / kBONK are 1000x HL markets — the underlying token is PEPE / BONK.
function normalize(ticker) {
  return ticker.replace(/^k(?=[A-Z])/, "").toUpperCase();
}

function cacheGet(key) {
  if (mem.has(key)) return mem.get(key);
  try {
    const raw = localStorage.getItem(key);
    if (raw) { const v = JSON.parse(raw); mem.set(key, v); return v; }
  } catch { /* localStorage blocked */ }
  return undefined;
}
function cacheSet(key, val) {
  mem.set(key, val);
  try { localStorage.setItem(key, JSON.stringify(val)); } catch { /* ignore */ }
}

export async function resolveLinks(ticker) {
  const sym = normalize(ticker);
  const key = `cg:${sym}`;
  const hit = cacheGet(key);
  if (hit !== undefined) return hit; // includes cached null (definitively not found)

  try {
    const search = await fetch(`${BASE}/search?query=${encodeURIComponent(sym)}`).then((r) => {
      if (!r.ok) throw new Error(String(r.status));
      return r.json();
    });
    // pick the exact-symbol match (search is already market-cap ranked) — avoids
    // linking e.g. BTC to some random low-cap coin that merely contains "btc".
    const match = (search.coins || []).find((c) => (c.symbol || "").toUpperCase() === sym);
    if (!match) { cacheSet(key, null); return null; }

    const coin = await fetch(
      `${BASE}/coins/${match.id}?localization=false&tickers=false&market_data=false&community_data=false&developer_data=false&sparkline=false`
    ).then((r) => { if (!r.ok) throw new Error(String(r.status)); return r.json(); });

    const l = coin.links || {};
    const website = (l.homepage || []).find(Boolean) || null;
    const whitepaper = l.whitepaper && l.whitepaper.trim() ? l.whitepaper : null;
    const twitter = l.twitter_screen_name ? `https://x.com/${l.twitter_screen_name}` : null;
    const out = { name: coin.name, website, whitepaper, twitter, cg: `https://www.coingecko.com/en/coins/${match.id}` };
    cacheSet(key, out);
    return out;
  } catch {
    // network / 429 — don't cache, let a later view retry
    return undefined;
  }
}
