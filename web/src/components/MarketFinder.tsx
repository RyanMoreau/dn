import { useState } from "react";
import { getBook } from "../lib/hyperliquid.js";
import { absorb } from "../lib/basis.js";
import { fundingApr, signedPct, price, compact, usd, num } from "../lib/format.js";
import { usePersistedState } from "../lib/persist.js";
import CoinIcon from "./CoinIcon.jsx";

const PRESETS = [5000, 25000, 100000, 500000];
const CANDIDATES = 14; // how many top-APR markets to deep-walk the book for
const SLIP_OPTS = [
  { label: "0.10%", bps: 10 },
  { label: "0.25%", bps: 25 },
  { label: "0.50%", bps: 50 },
  { label: "Any", bps: Infinity },
];

// "Find me the best market for this size." Filters by direction + rough
// liquidity (OI), then walks the real book on the top candidates so the
// ranking reflects what YOUR size actually fills at — not just headline APR.
export default function MarketFinder({ markets, onPick }) {
  const [size, setSize] = usePersistedState("mb:finderSize", 25000);
  const [dir, setDir] = usePersistedState("mb:finderDir", "short"); // short = collect positive funding
  const [slip, setSlip] = usePersistedState("mb:finderSlip", 25);
  const [results, setResults] = useState<any>(null);
  const [busy, setBusy] = useState(false);

  const run = async () => {
    const usdSize = Number(size) || 0;
    if (!markets || usdSize <= 0) return;
    setBusy(true);
    const side = dir === "short" ? "sell" : "buy";

    // cheap pre-filter: right funding sign + deep enough to bother walking
    const eligible = markets
      .filter((m) => (dir === "short" ? m.funding > 0 : m.funding < 0))
      .filter((m) => m.openInterest >= usdSize * 4)
      .sort((a, b) => Math.abs(fundingApr(b.funding)) - Math.abs(fundingApr(a.funding)))
      .slice(0, CANDIDATES);

    const walked = await Promise.all(
      eligible.map(async (m) => {
        try {
          const book = await getBook(m.coin);
          const a = absorb(book, side, usdSize);
          const apr = fundingApr(m.funding);
          const slipFrac = a.slippageBps / 1e4;
          const cost = 0.00035 * 2 * 2 + 2 * slipFrac; // fees(2 legs,in+out) + slip(in+out)
          const recoupHrs = m.funding > 0 ? cost / m.funding : Infinity;
          return { ...m, apr, absorb: a, recoupHrs };
        } catch {
          return null;
        }
      })
    );

    const ranked = walked
      .filter(Boolean)
      .filter((r) => !r.absorb.exhausted && r.absorb.slippageBps <= slip)
      .sort((a, b) => Math.abs(b.apr) - Math.abs(a.apr));

    setResults({ ranked, size: usdSize, side, dir });
    setBusy(false);
  };

  return (
    <div className="finder card">
      <div className="card-h">
        <span>Market Finder</span>
        <span className="acid">SIZE-AWARE</span>
      </div>
      <div className="finder-controls">
        <div className="seg">
          <button className={`dir-short ${dir === "short" ? "on" : ""}`} onClick={() => setDir("short")}>Short · collect +funding</button>
          <button className={`dir-long ${dir === "long" ? "on" : ""}`} onClick={() => setDir("long")}>Long · collect −funding</button>
        </div>
        <div className="calc-input">
          <span className="pfx">$</span>
          <input type="number" value={size} min="0" step="1000" onChange={(e) => setSize(e.target.value)} />
        </div>
        <div className="finder-slip">
          <span className="slip-label">Max slippage</span>
          <div className="seg small">
            {SLIP_OPTS.map((o) => (
              <button key={o.label} className={slip === o.bps ? "on" : ""} onClick={() => setSlip(o.bps)}>{o.label}</button>
            ))}
          </div>
        </div>
        <button className="btn primary" onClick={run} disabled={busy}>{busy ? "Walking books…" : "Find markets"}</button>
        <div className="presets" style={{ padding: "0 16px 14px" }}>
          {PRESETS.map((p) => (
            <button key={p} className={Number(size) === p ? "on" : ""} onClick={() => setSize(p)}>${compact(p)}</button>
          ))}
        </div>
      </div>

      {results && (
        <div className="finder-results">
          {results.ranked.length === 0 ? (
            <div className="empty" style={{ padding: "24px" }}>
              No {results.dir} market takes {usd(results.size, 0)} under that slippage. Loosen the budget or size down.
            </div>
          ) : (
            <>
              <div className="finder-row finder-head">
                <span>Best {results.dir} for {usd(results.size, 0)}</span>
                <span>Funding APR</span>
                <span className="col-hide-sm">Your fill</span>
                <span className="col-hide-sm">Slippage</span>
                <span>Recoup</span>
              </div>
              {results.ranked.map((r, i) => (
                <div className="finder-row" key={r.coin} onClick={() => onPick(r.coin)}>
                  <span className="fr-sym">
                    <span className="fr-rank">{i + 1}</span>
                    <CoinIcon coin={r.coin} />
                    <span className="nm">{r.coin}</span>
                  </span>
                  <span className={`num ${r.apr > 0 ? "pos" : "neg"}`}>{signedPct(r.apr / 100, 1)}</span>
                  <span className="num col-hide-sm">{price(r.absorb.avgPx)}</span>
                  <span className="num col-hide-sm">{num(r.absorb.slippageBps / 100, 3)}%</span>
                  <span className="num">{Number.isFinite(r.recoupHrs) ? `${num(r.recoupHrs, 1)}h` : "—"}</span>
                </div>
              ))}
              <p className="calc-foot" style={{ padding: "0 16px 14px" }}>
                Ranked by funding APR among markets that absorb {usd(results.size, 0)} under {results.side === "sell" ? "the ask" : "the bid"} within budget.
                "Recoup" = hours of funding to cover round-trip fees + slippage. Click a row to open it.
              </p>
            </>
          )}
        </div>
      )}
    </div>
  );
}
