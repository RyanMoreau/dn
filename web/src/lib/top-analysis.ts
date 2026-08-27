import { getPerpPositions } from "./hyperliquid.js";
import type { LeanPosition } from "../types";

// Aggregate the top wallets' perp positions into positioning sentiment:
// long/short skew, most-held coins, net crowd bias per coin. Throttled +
// cached (1h) so it doesn't spam the API.
const KEY = "mb:topAnalysis2"; // v2: includes per-wallet position counts
const TTL = 60 * 60 * 1000;
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

export function getCachedAnalysis() {
  try {
    const raw = localStorage.getItem(KEY);
    if (raw) { const c = JSON.parse(raw); if (Date.now() - c.t < TTL) return c.v; }
  } catch { /* ignore */ }
  return null;
}

export async function analyzeTop(wallets: { address: string }[], { onProgress, signal }: { onProgress?: (done: number, total: number) => void; signal?: { aborted: boolean } } = {}) {
  const cached = getCachedAnalysis();
  if (cached) return cached;

  const addrs = wallets.map((w) => w.address);
  const per = new Map<string, any>();
  const byWallet: Record<string, number> = {}; // address -> open position count
  let longN = 0, shortN = 0, withPos = 0, done = 0, i = 0;
  const LIMIT = 5;

  const worker = async () => {
    while (i < addrs.length) {
      if (signal?.aborted) return;
      const a = addrs[i++];
      let pos: LeanPosition[] = [];
      try { pos = await getPerpPositions(a); } catch { /* skip */ }
      byWallet[a] = pos.length;
      if (pos.length) withPos++;
      for (const p of pos) {
        const e = per.get(p.coin) || { coin: p.coin, holders: 0, longCount: 0, shortCount: 0, longN: 0, shortN: 0 };
        e.holders++;
        if (p.side === "long") { e.longCount++; e.longN += p.notional; longN += p.notional; }
        else { e.shortCount++; e.shortN += p.notional; shortN += p.notional; }
        per.set(p.coin, e);
      }
      done++;
      onProgress?.(done, addrs.length);
      await sleep(80);
    }
  };
  await Promise.all(Array.from({ length: LIMIT }, worker));

  const coins = [...per.values()]
    .map((e) => ({ ...e, net: e.longN - e.shortN, total: e.longN + e.shortN }))
    .sort((a, b) => b.holders - a.holders);
  const totalN = longN + shortN;
  const mostHeld = coins[0] || null;
  const v = {
    analyzed: done,
    withPositions: withPos,
    longN, shortN,
    longPct: totalN ? (longN / totalN) * 100 : 0,
    totalN,
    mostHeld: mostHeld ? { coin: mostHeld.coin, holders: mostHeld.holders } : null,
    coins,
    byWallet,
  };
  try { localStorage.setItem(KEY, JSON.stringify({ t: Date.now(), v })); } catch { /* ignore */ }
  return v;
}
