import { useEffect, useRef, useState } from "react";
import { useParams, Link } from "react-router-dom";
import { createChart } from "lightweight-charts";
import { getMarkets, getFundingHistory, getBook, getPredictedFundings } from "../lib/hyperliquid.js";
import { resolveLinks } from "../lib/coingecko.js";
import { fundingApr, signedPct, pct, bps, price, compact, usd, num } from "../lib/format.js";
import { fundingStats, breakeven, fundingWindows } from "../lib/basis.js";
import { useVisiblePolling } from "../lib/usePolling.js";
import CoinIcon from "../components/CoinIcon.jsx";
import SizeCalculator from "../components/SizeCalculator.jsx";
import VenueFunding from "../components/VenueFunding.jsx";

export default function Coin() {
  const { coin = "" } = useParams();
  const [mkt, setMkt] = useState<any>(null);
  const [funding, setFunding] = useState<any>(null);
  const [book, setBook] = useState<any>(null);
  const [venues, setVenues] = useState<any>(null);
  const [links, setLinks] = useState<any>(null);
  const [err, setErr] = useState<string | null>(null);
  const [venuesErr, setVenuesErr] = useState<string | null>(null);
  const [bookErr, setBookErr] = useState<string | null>(null);

  // one-shot loads on coin change
  useEffect(() => {
    let live = true;
    setMkt(null); setFunding(null); setBook(null); setVenues(null); setLinks(null);
    setErr(null); setVenuesErr(null); setBookErr(null);
    resolveLinks(coin).then((l) => live && setLinks(l || null)).catch(() => {});
    getMarkets().then((m) => live && setMkt(m.find((x) => x.coin === coin) || null)).catch((e) => setErr(e.message));
    getFundingHistory(coin).then((f) => live && setFunding(f)).catch((e) => setErr(e.message));
    getPredictedFundings().then((m) => live && setVenues(m.get(coin) || [])).catch((e) => live && setVenuesErr(e?.message || "unavailable"));
    return () => { live = false; };
  }, [coin]);

  // live order book — polled only while the tab is visible
  useVisiblePolling(
    () => getBook(coin).then((b) => { setBook(b); setBookErr(null); }).catch((e) => setBookErr(e?.message || "unavailable")),
    4000,
    [coin],
  );

  const stats = funding ? fundingStats(funding) : null;
  const win = funding ? fundingWindows(funding) : null;
  const wfmt = (v) => (v == null ? "—" : signedPct(v / 100, 0));
  // Which way to actually trade: positive funding pays shorts (short the perp),
  // negative pays longs (long the perp). Getting this backwards is the costly
  // mistake, so the card computes it and colors it (short=red, long=green,
  // matching the size-calculator toggle).
  const isShort = mkt ? mkt.funding >= 0 : true;
  const dirWord = isShort ? "Short" : "Long";
  const hedgeWord = isShort ? "long spot" : "short spot";
  const dirClass = isShort ? "neg" : "pos";
  const collectApr = mkt ? Math.abs(fundingApr(mkt.funding)) : 0;
  const be = mkt ? breakeven({ fundingPerInterval: Math.abs(mkt.funding), intervalHours: 1 }) : null;
  const venueCount = venues?.length || 3;

  return (
    <>
      <div className="detail-head">
        <div className="coin-actions">
          <Link to="/" className="btn" style={{ padding: "8px 12px" }}>← Board</Link>
          {mkt && <span className="lev">{mkt.maxLeverage}× max</span>}
          <div className="coin-meta">
            <a className="link-btn trade" href={`https://app.hyperliquid.xyz/trade/${coin}`} target="_blank" rel="noreferrer">Trade on Hyperliquid ↗</a>
            {links?.website && <a className="link-btn" href={links.website} target="_blank" rel="noreferrer">Website ↗</a>}
            {links?.whitepaper && <a className="link-btn" href={links.whitepaper} target="_blank" rel="noreferrer">Docs ↗</a>}
            {links?.cg && <a className="link-btn subtle" href={links.cg} target="_blank" rel="noreferrer">CoinGecko ↗</a>}
          </div>
        </div>
        <div className="coin-title">
          <CoinIcon coin={coin} />
          <span className="big">{coin}</span>
          {mkt && <span className="px num">${price(mkt.mark)}</span>}
          {mkt && <span className={mkt.change24h >= 0 ? "pos" : "neg"} style={{ fontSize: 16 }}>{signedPct(mkt.change24h)}</span>}
        </div>
      </div>

      {err && <div className="err">{err}</div>}

      <div className="hero" style={{ marginTop: 0 }}>
        <Stat k="Funding 1h" v={mkt ? pct(mkt.funding, 4) : "—"} tone={mkt?.funding} />
        <Stat k="Funding APR" v={mkt ? signedPct(fundingApr(mkt.funding) / 100, 1) : "—"} tone={mkt?.funding} accent />
        <Stat k="Premium" v={mkt ? bps(mkt.premium) : "—"} tone={mkt?.premium} />
        <Stat k="Open Interest" v={mkt ? `$${compact(mkt.openInterest)}` : "—"} />
      </div>

      <div className="eyebrow">Funding History · 30d</div>
      <div className="grid-2">
        <div className="card">
          <div className="card-h"><span>Annualized Funding APR</span><span className="acid">HOURLY BASIS</span></div>
          <div className="card-b">
            {funding ? <FundingChart data={funding} /> : <div className="loading">loading history</div>}
          </div>
        </div>
        <div className="card">
          <div className="card-h"><span>Order Book</span><span>{book ? "LIVE · 4s" : ""}</span></div>
          <div className="card-b book">
            {book ? <Book book={book} /> : <div className="loading">{bookErr ? "book unavailable — retrying" : "loading book"}</div>}
          </div>
        </div>
      </div>

      <div className="eyebrow">Execution · Can The Book Absorb It?</div>
      <div className="grid-2">
        <div className="card">
          <div className="card-h"><span>Size / Absorption</span><span>{book ? "LIVE" : ""}</span></div>
          <div className="card-b" style={{ padding: "14px 16px" }}>
            <SizeCalculator coin={coin} book={book} defaultSide={mkt ? (mkt.funding >= 0 ? "sell" : "buy") : undefined} />
          </div>
        </div>
        <div className="card">
          <div className="card-h"><span>Cross-Venue Funding</span><span className="acid">{venueCount || 3} VENUES</span></div>
          <div className="card-b" style={{ padding: "8px 4px" }}>
            {venuesErr && (!venues || !venues.length)
              ? <div className="loading">venues unavailable</div>
              : <VenueFunding entry={venues} />}
          </div>
        </div>
      </div>

      <div className="eyebrow">The Harvest</div>
      <div className="grid-2">
        <div className="card">
          <div className="kv"><span className="k">Carry setup</span><span className="v carry-v"><span className={`pill ${dirClass}`}>{dirWord.toUpperCase()}</span><span>{coin}-PERP · {hedgeWord} / hedge</span></span></div>
          <div className="kv"><span className="k">You collect</span><span className="v acid">{mkt ? `+${collectApr.toFixed(1)}% APR` : "—"}</span></div>
          <div className="kv"><span className="k">Funding trend</span><span className="v num">{win ? `4h ${wfmt(win.h4)} · 24h ${wfmt(win.h24)} · 7d ${wfmt(win.d7)}` : "—"}</span></div>
          <div className="kv"><span className="k">Paid</span><span className="v">Hourly · {mkt && mkt.funding >= 0 ? "shorts receive" : "longs receive"}</span></div>
          <div className="kv"><span className="k">Next funding</span><span className="v"><Countdown /></span></div>
          <div className="kv"><span className="k">Est. on $10,000</span><span className="v pos">{mkt ? `+${usd((10000 * collectApr) / 100, 0)} / yr` : "—"}</span></div>
        </div>
        <div className="card">
          <div className="kv"><span className="k">Fee break-even</span>
            <span className="v">{be ? (Number.isFinite(be.hours) ? `${be.hours.toFixed(1)}h of carry` : "never — funding ≤ 0") : "—"}</span>
          </div>
          <div className="kv"><span className="k">Round-trip cost</span><span className="v num">{be ? `${(be.cost * 100).toFixed(3)}% (2 legs, in+out)` : "—"}</span></div>
          <div className="kv"><span className="k">30d mean funding</span><span className="v num">{stats ? signedPct(stats.meanApr / 100, 1) + " APR" : "—"}</span></div>
          <div className="kv"><span className="k">30d positive</span>
            <span className={`v num ${stats && stats.posPct >= 60 ? "pos" : stats && stats.posPct < 40 ? "neg" : ""}`}>{stats ? `${stats.posPct.toFixed(0)}% of the time` : "—"}</span>
          </div>
          <div className="kv"><span className="k">Stability</span><span className="v"><StabilityBar v={stats?.stability} /></span></div>
        </div>
      </div>
    </>
  );
}

// Counts down to the next hourly HL funding (charged on the hour, UTC).
function Countdown() {
  const [s, setS] = useState(secsToHour());
  useEffect(() => {
    const t = setInterval(() => setS(secsToHour()), 1000);
    return () => clearInterval(t);
  }, []);
  const m = Math.floor(s / 60);
  return <span className="num">{String(m).padStart(2, "0")}:{String(s % 60).padStart(2, "0")}</span>;
}
function secsToHour() {
  const now = new Date();
  return 3600 - (now.getUTCMinutes() * 60 + now.getUTCSeconds());
}

function StabilityBar({ v }: any) {
  if (v == null) return <span>—</span>;
  const pctv = Math.round(v * 100);
  const tone = v >= 0.66 ? "var(--acid)" : v >= 0.4 ? "var(--warn)" : "var(--neg)";
  return (
    <span className="stab">
      <span className="stab-track"><span className="stab-fill" style={{ width: `${pctv}%`, background: tone }} /></span>
      <span className="num" style={{ color: tone }}>{pctv}</span>
    </span>
  );
}

function FundingChart({ data }: any) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!ref.current) return;
    const chart = createChart(ref.current, {
      autoSize: true, // v4 ResizeObserver — fits the container on any reflow
      layout: { background: { color: "transparent" }, textColor: "#6b7580", fontFamily: "IBM Plex Mono" },
      grid: { vertLines: { color: "#191d24" }, horzLines: { color: "#191d24" } },
      rightPriceScale: { borderColor: "#23282f" },
      timeScale: { borderColor: "#23282f", timeVisible: true },
      crosshair: { vertLine: { color: "#c9f75d55" }, horzLine: { color: "#c9f75d55" } },
    });
    const series = chart.addAreaSeries({
      lineColor: "#c9f75d",
      topColor: "rgba(201,247,93,0.18)",
      bottomColor: "rgba(201,247,93,0)",
      lineWidth: 2,
      priceFormat: { type: "custom", formatter: (v) => `${v.toFixed(0)}%` },
    });
    series.setData(data.map((d) => ({ time: d.time, value: fundingApr(d.funding) })));
    const baseline = chart.addLineSeries({ color: "#23282f", lineWidth: 1, lineStyle: 2, priceLineVisible: false, lastValueVisible: false });
    baseline.setData(data.map((d) => ({ time: d.time, value: 0 })));
    chart.timeScale().fitContent();
    return () => chart.remove();
  }, [data]);
  return <div ref={ref} className="chart-mount" />;
}

function Book({ book }: any) {
  const asks = book.asks.slice(0, 8).reverse();
  const bids = book.bids.slice(0, 8);
  const maxSz = Math.max(...[...asks, ...bids].map((l) => l.sz), 1);
  const spread = bids[0] && asks[asks.length - 1] ? asks[asks.length - 1].px - bids[0].px : 0;
  return (
    <>
      {asks.map((l, i) => <Row key={`a${i}`} l={l} side="ask" max={maxSz} />)}
      <div className="mid">SPREAD {spread ? price(spread) : "—"}</div>
      {bids.map((l, i) => <Row key={`b${i}`} l={l} side="bid" max={maxSz} />)}
    </>
  );
}
function Row({ l, side, max }: any) {
  return (
    <div className={`brow ${side}`}>
      <div className="depth" style={{ width: `${(l.sz / max) * 100}%` }} />
      <span className="px">{price(l.px)}</span>
      <span>{l.sz.toFixed(3)}</span>
      <span className="flat">{num(l.px * l.sz, 0)}</span>
    </div>
  );
}
function Stat({ k, v, tone, accent }: any) {
  const c = accent ? "accent" : tone > 0 ? "pos" : tone < 0 ? "neg" : "";
  return (
    <div className="cell">
      <div className="k">{k}</div>
      <div className={`v ${c}`}>{v}</div>
    </div>
  );
}
