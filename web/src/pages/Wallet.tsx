import { useEffect, useState } from "react";
import { useParams, useNavigate } from "react-router-dom";
import { getAccount, getUserFunding, getMarkets } from "../lib/hyperliquid.js";
import { usd, price, signedPct, shortAddr, isAddress, compact, fundingApr } from "../lib/format.js";
import { useWallets, requestAddress } from "../lib/wallets.js";
import { getTopWallets, getCachedTopWallets } from "../lib/leaderboard.js";
import { analyzeTop, getCachedAnalysis } from "../lib/top-analysis.js";
import type { Account, FundingPayment, Market } from "../types";

export default function Wallet() {
  const { address } = useParams();
  const nav = useNavigate();
  const [input, setInput] = useState(address || "");
  const [data, setData] = useState<Account | null>(null);
  const [funding, setFunding] = useState<FundingPayment[] | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [picking, setPicking] = useState(false);
  const [top, setTop] = useState(() => getCachedTopWallets());
  const [topLoading, setTopLoading] = useState(false);
  const [topErr, setTopErr] = useState<string | null>(null);
  const [analysis, setAnalysis] = useState(() => getCachedAnalysis());
  const [analyzing, setAnalyzing] = useState(false);
  const [aprog, setAprog] = useState(0);
  const [fundingMap, setFundingMap] = useState<Map<string, number> | null>(null);
  const [topSort, setTopSort] = useState({ key: "av", dir: -1 });
  const wallets = useWallets();

  // ensure funding is loaded whenever we have an analysis (incl. from cache)
  useEffect(() => {
    if (analysis && !fundingMap) {
      getMarkets()
        .then((m) => setFundingMap(new Map(m.map((x) => [x.coin, fundingApr(x.funding)]))))
        .catch(() => {});
    }
  }, [analysis, fundingMap]);

  const byWallet = analysis?.byWallet || {};
  const enrichedTop = top ? top.map((w) => ({ ...w, positions: w.address in byWallet ? byWallet[w.address] : null })) : [];
  const sv = (w) => { const v = w[topSort.key]; return v == null ? -Infinity : v; };
  const sortedTop = [...enrichedTop].sort((a, b) => (sv(a) - sv(b)) * topSort.dir);
  const clickTopHead = (k) => setTopSort((s) => ({ key: k, dir: s.key === k ? -s.dir : -1 }));
  const arrow = (k) => (topSort.key === k ? <span className="arr">{topSort.dir < 0 ? "▾" : "▴"}</span> : null);

  const runAnalysis = () => {
    if (analysis || analyzing || !top) return;
    setAnalyzing(true); setAprog(0);
    Promise.all([
      analyzeTop(top, { onProgress: (d) => setAprog(d) }),
      getMarkets().catch(() => [] as Market[]),
    ])
      .then(([a, mkts]) => {
        setFundingMap(new Map(mkts.map((m) => [m.coin, fundingApr(m.funding)])));
        setAnalysis(a);
      })
      .finally(() => setAnalyzing(false));
  };

  const browseTop = () => {
    if (top || topLoading) return;
    setTopLoading(true); setTopErr(null);
    getTopWallets(100)
      .then((t) => setTop(t))
      .catch(() => setTopErr("Couldn't load the leaderboard."))
      .finally(() => setTopLoading(false));
  };

  useEffect(() => {
    if (!address) { setData(null); return; }
    if (!isAddress(address)) { setErr("Not a valid 0x address."); return; }
    setLoading(true); setErr(null);
    let live = true;
    Promise.all([getAccount(address), getUserFunding(address).catch(() => [])])
      .then(([a, f]) => { if (!live) return; setData(a); setFunding(f); })
      .catch((e) => live && setErr(e.message))
      .finally(() => live && setLoading(false));
    return () => { live = false; };
  }, [address]);

  const submit = (e) => {
    e?.preventDefault();
    const a = input.trim();
    if (!isAddress(a)) { setErr("Enter a valid 0x wallet address."); return; }
    nav(`/wallet/${a}`);
  };

  const connect = () => {
    setErr(null);
    if (wallets.length === 0 && !window.ethereum) {
      setErr("No browser wallet detected. Paste an address instead.");
      return;
    }
    if (wallets.length <= 1 && !window.ethereum) {
      pick(wallets[0]?.provider);
      return;
    }
    setPicking(true);
  };

  const pick = async (provider) => {
    setPicking(false);
    try {
      const a = await requestAddress(provider);
      setInput(a); nav(`/wallet/${a}`);
    } catch { setErr("Wallet connection cancelled."); }
  };

  const fundingTotal = funding?.reduce((s, f) => s + f.usdc, 0) ?? 0;

  return (
    <>
      <div className="eyebrow">Positions · Read-only</div>
      <form className="wallet-in" onSubmit={submit}>
        <input className="search" placeholder="Paste any Hyperliquid address  0x…" value={input} onChange={(e) => setInput(e.target.value)} />
        <button className="btn primary" type="submit">View</button>
        <button className="btn" type="button" onClick={connect}>Connect Wallet</button>
      </form>

      {picking && (
        <div className="picker-overlay" onClick={() => setPicking(false)}>
          <div className="picker" onClick={(e) => e.stopPropagation()}>
            <div className="picker-h">Choose a wallet</div>
            {wallets.map((w) => (
              <button key={w.info.uuid} className="picker-row" onClick={() => pick(w.provider)}>
                <img src={w.info.icon} alt="" width="24" height="24" />
                <span>{w.info.name}</span>
                <span className="picker-rdns">{w.info.rdns}</span>
              </button>
            ))}
            {window.ethereum && wallets.length === 0 && (
              <button className="picker-row" onClick={() => pick(window.ethereum)}>
                <span className="picker-generic">◈</span>
                <span>Injected wallet</span>
              </button>
            )}
            <button className="picker-cancel" onClick={() => setPicking(false)}>Cancel</button>
          </div>
        </div>
      )}
      <p style={{ color: "var(--ink-3)", fontSize: 11, marginBottom: 8 }}>
        Positions are public on-chain state — this reads them straight from Hyperliquid. No signing, no keys, nothing leaves your browser.
      </p>

      {err && <div className="err">{err}</div>}
      {loading && <div className="loading">reading chain state</div>}

      {!address && !loading && !top && (
        <div className="empty">
          <div className="lg">Enter an address to inspect its book</div>
          <div>Paste any Hyperliquid address or connect your wallet — everything here is read-only.</div>
          <button className="btn" style={{ marginTop: 18 }} onClick={browseTop} disabled={topLoading}>
            {topLoading ? "Loading leaderboard… (one-time)" : "Browse the top 100 wallets →"}
          </button>
          {topErr && <div className="err" style={{ marginTop: 12 }}>{topErr}</div>}
        </div>
      )}

      {!address && top && (
        <>
          <div className="eyebrow">Top 100 · Positioning Sentiment</div>
          {!analysis && (
            <button className="btn" onClick={runAnalysis} disabled={analyzing} style={{ marginBottom: 8 }}>
              {analyzing ? `Reading books… ${aprog}/100` : "Analyze the top 100's positions →"}
            </button>
          )}
          {analysis && <AnalysisPanel a={analysis} funding={fundingMap} />}

          <div className="eyebrow">Top 100 Wallets · by account value</div>
          <div className="tbl-wrap" style={{ maxHeight: 560, overflowY: "auto" }}>
            <table>
              <thead>
                <tr>
                  <th style={{ textAlign: "left" }}>#</th>
                  <th style={{ textAlign: "left" }}>Wallet</th>
                  <th className={topSort.key === "positions" ? "sorted" : ""} onClick={() => clickTopHead("positions")}>Positions{arrow("positions")}</th>
                  <th className={topSort.key === "av" ? "sorted" : ""} onClick={() => clickTopHead("av")}>Account value{arrow("av")}</th>
                  <th className={`col-hide-sm ${topSort.key === "pnlDay" ? "sorted" : ""}`} onClick={() => clickTopHead("pnlDay")}>24h PnL{arrow("pnlDay")}</th>
                </tr>
              </thead>
              <tbody>
                {sortedTop.map((w, i) => (
                  <tr key={w.address} onClick={() => { setInput(w.address); nav(`/wallet/${w.address}`); }}>
                    <td style={{ textAlign: "left", color: "var(--ink-3)" }}>{i + 1}</td>
                    <td style={{ textAlign: "left" }}>
                      <span className="nm">{w.name || shortAddr(w.address)}</span>
                      {w.name && <span className="lev"> {shortAddr(w.address)}</span>}
                    </td>
                    <td className={`num ${w.positions ? "acid" : "flat"}`}>{w.positions == null ? "—" : w.positions}</td>
                    <td className="num">{usd(w.av, 0)}</td>
                    <td className={`num col-hide-sm ${w.pnlDay >= 0 ? "pos" : "neg"}`}>{usd(w.pnlDay, 0)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <p className="board-foot">Click any wallet to inspect its positions. Ranked by account value from the Hyperliquid leaderboard.</p>
        </>
      )}

      {data && !loading && (
        <>
          {top && (
            <button className="btn" style={{ margin: "4px 0 14px", padding: "8px 12px" }} onClick={() => { setInput(""); nav("/wallet"); }}>
              ← Top 100 wallets
            </button>
          )}
          <div className="hero" style={{ marginTop: 8 }}>
            <Cell k="Account Value" v={usd(data.accountValue)} accent />
            <Cell k="Total Notional" v={`$${compact(data.totalNotional)}`} />
            <Cell k="Withdrawable" v={usd(data.withdrawable)} />
            <Cell k="Funding 30d" v={usd(fundingTotal)} tone={fundingTotal} />
          </div>

          <div className="eyebrow">Open Positions · {shortAddr(address)}</div>
          {data.positions.length === 0 ? (
            <div className="empty">No open perp positions on this account.</div>
          ) : (
            <div className="tbl-wrap">
              <table>
                <thead>
                  <tr>
                    <th style={{ textAlign: "left" }}>Market</th>
                    <th>Side</th><th>Size</th><th>Entry</th><th>Notional</th>
                    <th>uPnL</th><th>ROE</th><th className="col-hide">Liq.</th><th className="col-hide">Lev</th>
                  </tr>
                </thead>
                <tbody>
                  {data.positions.map((p) => (
                    <tr key={p.coin}>
                      <td><span className="nm">{p.coin}</span></td>
                      <td className={p.side === "long" ? "pos" : "neg"}>{p.side.toUpperCase()}</td>
                      <td className="num">{Math.abs(p.size)}</td>
                      <td className="num">{price(p.entryPx)}</td>
                      <td className="num">{usd(p.notional, 0)}</td>
                      <td className={`num ${p.unrealizedPnl >= 0 ? "pos" : "neg"}`}>{usd(p.unrealizedPnl, 0)}</td>
                      <td className={`num ${p.returnOnEquity >= 0 ? "pos" : "neg"}`}>{signedPct(p.returnOnEquity)}</td>
                      <td className="num col-hide">{p.liquidationPx ? price(p.liquidationPx) : "—"}</td>
                      <td className="num col-hide">{p.leverage ? `${p.leverage}×` : "—"}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}

          {data.spotBalances.length > 0 && (
            <>
              <div className="eyebrow">Spot Balances</div>
              <div className="card">
                {data.spotBalances.filter((b) => b.total > 0).map((b) => (
                  <div className="kv" key={b.coin}><span className="k">{b.coin}</span><span className="v num">{b.total}</span></div>
                ))}
              </div>
            </>
          )}
        </>
      )}
    </>
  );
}

function Cell({ k, v, foot, accent, tone }: any) {
  const c = accent ? "accent" : tone > 0 ? "pos" : tone < 0 ? "neg" : "";
  return (
    <div className="cell">
      <div className="k">{k}</div>
      <div className={`v ${c}`}>{v}</div>
      {foot && <div className="foot">{foot}</div>}
    </div>
  );
}

function BiasBar({ longCount, shortCount }: any) {
  const tot = longCount + shortCount || 1;
  const lp = (longCount / tot) * 100;
  return (
    <span className="bias" title={`${longCount} long · ${shortCount} short`}>
      <span className="bias-l" style={{ width: `${lp}%` }} />
      <span className="bias-s" style={{ width: `${100 - lp}%` }} />
    </span>
  );
}

// Aggregate positioning of the top 100 — long/short skew, most-held, and crowd
// bias per coin joined to live funding (the sentiment → harvest tie).
function AnalysisPanel({ a, funding }: any) {
  const long = a.longPct >= 50;
  const [sort, setSort] = useState({ key: "holders", dir: -1 });
  const val = (c, k) => {
    if (k === "coin") return c.coin;
    if (k === "funding") return funding?.get(c.coin) ?? -Infinity;
    if (k === "long") return c.longCount / (c.longCount + c.shortCount || 1);
    return c[k];
  };
  const sorted = [...a.coins].sort((x, y) => {
    const xv = val(x, sort.key), yv = val(y, sort.key);
    return typeof xv === "string" ? xv.localeCompare(yv) * sort.dir : (xv - yv) * sort.dir;
  });
  const click = (k) => setSort((s) => ({ key: k, dir: s.key === k ? -s.dir : k === "coin" ? 1 : -1 }));
  const H = ({ k, label, left }: any) => (
    <th className={sort.key === k ? "sorted" : ""} onClick={() => click(k)} style={left ? { textAlign: "left" } : undefined}>
      {label}{sort.key === k && <span className="arr">{sort.dir < 0 ? "▾" : "▴"}</span>}
    </th>
  );
  return (
    <>
      <div className="hero" style={{ marginTop: 0 }}>
        <Cell k="Books with positions" v={`${a.withPositions}/${a.analyzed}`} />
        <Cell k="Crowd bias" v={`${a.longPct.toFixed(0)}% long`} tone={long ? 1 : -1} foot="by notional" />
        <Cell k="Most held" v={a.mostHeld ? a.mostHeld.coin : "—"} accent foot={a.mostHeld ? `${a.mostHeld.holders} of ${a.analyzed} wallets` : ""} />
        <Cell k="Total notional" v={`$${compact(a.totalN)}`} foot="open, across the 100" />
      </div>
      <div className="tbl-wrap" style={{ marginTop: 12, maxHeight: 480, overflowY: "auto" }}>
        <table>
          <thead>
            <tr>
              <H k="coin" label="Coin" left />
              <H k="holders" label="Holders" />
              <H k="long" label="Long / short" left />
              <th className={`col-hide-sm ${sort.key === "net" ? "sorted" : ""}`} onClick={() => click("net")}>Net{sort.key === "net" && <span className="arr">{sort.dir < 0 ? "▾" : "▴"}</span>}</th>
              <H k="funding" label="Funding / yr" />
            </tr>
          </thead>
          <tbody>
            {sorted.map((c) => {
              const f = funding?.get(c.coin);
              return (
                <tr key={c.coin}>
                  <td style={{ textAlign: "left" }}><span className="nm">{c.coin}</span></td>
                  <td className="num">{c.holders}</td>
                  <td style={{ textAlign: "left" }}>
                    <BiasBar longCount={c.longCount} shortCount={c.shortCount} />
                    <span className="lev" style={{ marginLeft: 8 }}>{c.longCount}L · {c.shortCount}S</span>
                  </td>
                  <td className={`num col-hide-sm ${c.net >= 0 ? "pos" : "neg"}`}>{c.net >= 0 ? "+" : "−"}${compact(Math.abs(c.net))}</td>
                  <td className={`num ${f == null ? "flat" : f > 0 ? "pos" : "neg"}`}>{f == null ? "—" : signedPct(f / 100, 1)}</td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      <p className="board-foot">
        Crowded longs push funding positive → shorts collect; crowded shorts push it negative → longs collect. Match the bias against the funding column to read where the harvest is. Cached 1h.
      </p>
    </>
  );
}
