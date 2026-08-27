import { getFundingHistory } from "./hyperliquid.js";
import { fundingWindows } from "./basis.js";

// Per-coin trailing funding averages (4h/24h/7d), cached ~10min so flipping
// Advanced on/off — or revisiting — doesn't refetch 7d history every time.
const mem = new Map();
const TTL = 10 * 60 * 1000;

export async function getWindows(coin) {
  const now = Date.now();
  const hit = mem.get(coin);
  if (hit && now - hit.t < TTL) return hit.v;
  try {
    const raw = localStorage.getItem(`fw:${coin}`);
    if (raw) {
      const c = JSON.parse(raw);
      if (now - c.t < TTL) { mem.set(coin, c); return c.v; }
    }
  } catch { /* ignore */ }

  const hist = await getFundingHistory(coin, now - 7 * 864e5); // 7 days
  const v = fundingWindows(hist);
  const rec = { t: now, v };
  mem.set(coin, rec);
  try { localStorage.setItem(`fw:${coin}`, JSON.stringify(rec)); } catch { /* ignore */ }
  return v;
}

// Gently concurrency-limited enrichment — low concurrency + a per-request
// delay so we never trip Hyperliquid's rate limit (which cascades into the
// main feed). Callers should also cap how many coins they pass in.
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
export async function enrichWindows(coins: string[], onOne: (coin: string, v: any) => void, { limit = 3, delayMs = 130, signal }: { limit?: number; delayMs?: number; signal?: { aborted: boolean } } = {}) {
  let i = 0;
  const worker = async () => {
    while (i < coins.length) {
      if (signal?.aborted) return;
      const c = coins[i++];
      const cached = mem.has(c);
      try { const v = await getWindows(c); if (!signal?.aborted) onOne(c, v); } catch { /* skip */ }
      if (delayMs && !cached) await sleep(delayMs); // no need to pace cache hits
    }
  };
  await Promise.all(Array.from({ length: limit }, worker));
}
