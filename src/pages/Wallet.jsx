import { useEffect, useState } from "react";
import { useParams, useNavigate } from "react-router-dom";
import { getAccount, getUserFunding } from "../lib/hyperliquid.js";
import { usd, price, signedPct, shortAddr, isAddress, compact } from "../lib/format.js";
import { useWallets, requestAddress } from "../lib/wallets.js";
import { getTopWallets } from "../lib/leaderboard.js";

export default function Wallet() {
  const { address } = useParams();
  const nav = useNavigate();
  const [input, setInput] = useState(address || "");
  const [data, setData] = useState(null);
  const [funding, setFunding] = useState(null);
  const [err, setErr] = useState(null);
  const [loading, setLoading] = useState(false);
  const [picking, setPicking] = useState(false);
  const [top, setTop] = useState(null);
  const [topLoading, setTopLoading] = useState(false);
  const [topErr, setTopErr] = useState(null);
  const wallets = useWallets();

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
          <div className="eyebrow">Top 100 Wallets · by account value</div>
          <div className="tbl-wrap" style={{ maxHeight: 560, overflowY: "auto" }}>
            <table>
              <thead>
                <tr>
                  <th style={{ textAlign: "left" }}>#</th>
                  <th style={{ textAlign: "left" }}>Wallet</th>
                  <th>Account value</th>
                  <th className="col-hide-sm">24h PnL</th>
                </tr>
              </thead>
              <tbody>
                {top.map((w, i) => (
                  <tr key={w.address} onClick={() => { setInput(w.address); nav(`/wallet/${w.address}`); }}>
                    <td style={{ textAlign: "left", color: "var(--ink-3)" }}>{i + 1}</td>
                    <td style={{ textAlign: "left" }}>
                      <span className="nm">{w.name || shortAddr(w.address)}</span>
                      {w.name && <span className="lev"> {shortAddr(w.address)}</span>}
                    </td>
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

function Cell({ k, v, foot, accent, tone }) {
  const c = accent ? "accent" : tone > 0 ? "pos" : tone < 0 ? "neg" : "";
  return (
    <div className="cell">
      <div className="k">{k}</div>
      <div className={`v ${c}`}>{v}</div>
      {foot && <div className="foot">{foot}</div>}
    </div>
  );
}
