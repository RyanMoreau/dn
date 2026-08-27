// Hyperliquid public leaderboard (CORS-open, keyless). It's a ~36MB blob of
// every account, so we fetch it lazily (only when the user opens the browser),
// rank by account value, and cache just the top N in localStorage.
const URL = "https://stats-data.hyperliquid.xyz/Mainnet/leaderboard";
const KEY = "mb:topWallets";
const TTL = 6 * 60 * 60 * 1000; // 6h
let inflight: Promise<any> | null = null;

function pnl(row, window) {
  const w = (row.windowPerformances || []).find((x) => x[0] === window);
  return w ? parseFloat(w[1].pnl) || 0 : 0;
}

// Synchronous cache read (no fetch) so the list can restore instantly after
// navigating into a wallet and back — no re-hitting the API.
export function getCachedTopWallets() {
  try {
    const raw = localStorage.getItem(KEY);
    if (raw) {
      const c = JSON.parse(raw);
      if (Date.now() - c.t < TTL && Array.isArray(c.v)) return c.v;
    }
  } catch { /* ignore */ }
  return null;
}

export async function getTopWallets(n = 100) {
  try {
    const raw = localStorage.getItem(KEY);
    if (raw) {
      const c = JSON.parse(raw);
      if (Date.now() - c.t < TTL && Array.isArray(c.v)) return c.v;
    }
  } catch { /* ignore */ }

  if (!inflight) {
    inflight = fetch(URL)
      .then((r) => {
        if (!r.ok) throw new Error(`leaderboard ${r.status}`);
        return r.json();
      })
      .then((d) => {
        const rows = d.leaderboardRows || [];
        const top = rows
          .map((r) => ({
            address: r.ethAddress,
            av: parseFloat(r.accountValue) || 0,
            name: r.displayName || "",
            pnlDay: pnl(r, "day"),
            pnlAll: pnl(r, "allTime"),
          }))
          .filter((r) => r.address && r.av > 0)
          .sort((a, b) => b.av - a.av)
          .slice(0, n);
        try { localStorage.setItem(KEY, JSON.stringify({ t: Date.now(), v: top })); } catch { /* ignore */ }
        return top;
      })
      .finally(() => { inflight = null; });
  }
  return inflight;
}
