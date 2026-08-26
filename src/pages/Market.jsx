import { useEffect, useMemo, useRef, useState } from "react";
import { useNavigate } from "react-router-dom";

const IS_MAC = typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent);
import { getMarkets, getPredictedFundings, getFundingHistory } from "../lib/hyperliquid.js";
import { fundingApr, signedPct, pct, bps, compact, price, num } from "../lib/format.js";
import { cexComparison, fundingStats, qualityScore } from "../lib/basis.js";
import CoinIcon from "../components/CoinIcon.jsx";
import DataTable from "../components/DataTable.jsx";
import MarketFinder from "../components/MarketFinder.jsx";
import Sprout from "../components/Sprout.jsx";

const SCREEN_TOP_N = 30;

export default function Market() {
  const [rows, setRows] = useState(null);
  const [pred, setPred] = useState(null);
  const [err, setErr] = useState(null);
  const [q, setQ] = useState("");
  const [sort, setSort] = useState({ key: "apr", dir: -1 });
  const [screen, setScreen] = useState(false);
  const [quality, setQuality] = useState(new Map());
  const [screening, setScreening] = useState(false);
  const [refreshTick, setRefreshTick] = useState(0);
  const searchRef = useRef(null);
  const nav = useNavigate();

  // ⌘F / Ctrl+F focuses the filter (overriding the browser's native find),
  // Esc clears + blurs it.
  useEffect(() => {
    const onKey = (e) => {
      if ((e.metaKey || e.ctrlKey) && (e.key === "f" || e.key === "F")) {
        e.preventDefault();
        searchRef.current?.focus();
        searchRef.current?.select();
      } else if (e.key === "Escape" && document.activeElement === searchRef.current) {
        setQ("");
        searchRef.current?.blur();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  useEffect(() => {
    let live = true;
    const load = () =>
      Promise.all([getMarkets(), getPredictedFundings().catch(() => null)])
        .then(([m, p]) => { if (!live) return; setRows(m); if (p) setPred(p); setErr(null); setRefreshTick((x) => x + 1); })
        .catch((e) => live && setErr(e.message));
    load();
    const t = setInterval(load, 12000);
    return () => { live = false; clearInterval(t); };
  }, []);

  const enriched = useMemo(() => {
    if (!rows) return [];
    return rows.map((r) => {
      const cmp = pred ? cexComparison(pred.get(r.coin)) : null;
      const qy = quality.get(r.coin);
      const apr = fundingApr(r.funding);
      return {
        ...r,
        apr,
        vsCex: cmp ? cmp.spread : null,
        posPct: qy ? qy.posPct : null,
        stability: qy ? qy.stability : null,
        // blended so a live sign-flip demotes it (see basis.qualityScore)
        qscore: qy ? qualityScore({ currentApr: apr, meanApr: qy.meanApr, posPct: qy.posPct, stability: qy.stability }) : null,
      };
    });
  }, [rows, pred, quality]);

  // Stable-carry screen: lazily deep-enrich the top-N by |APR| with 30d stats.
  useEffect(() => {
    if (!screen || !rows) return;
    const top = [...enriched].sort((a, b) => Math.abs(b.apr) - Math.abs(a.apr)).slice(0, SCREEN_TOP_N);
    const missing = top.filter((r) => !quality.has(r.coin));
    if (missing.length === 0) return;
    let live = true;
    setScreening(true);
    Promise.all(
      missing.map((r) => getFundingHistory(r.coin).then((h) => [r.coin, fundingStats(h)]).catch(() => [r.coin, null]))
    ).then((pairs) => {
      if (!live) return;
      setQuality((prev) => {
        const next = new Map(prev);
        for (const [coin, st] of pairs) if (st) next.set(coin, st);
        return next;
      });
      setScreening(false);
    });
    return () => { live = false; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [screen, rows]);

  const view = useMemo(() => {
    const f = q.trim().toUpperCase();
    let list = enriched.filter((r) => !f || r.coin.includes(f));
    if (screen) list = list.filter((r) => r.qscore != null);
    const key = sortKey(sort.key);
    return list.sort((a, b) => {
      const av = a[key], bv = b[key];
      if (av == null) return 1;
      if (bv == null) return -1;
      if (typeof av === "string") return av.localeCompare(bv) * sort.dir;
      return (av - bv) * sort.dir;
    });
  }, [enriched, q, sort, screen]);

  const agg = useMemo(() => aggregate(enriched), [enriched]);
  const cols = screen ? SCREEN_COLS : BASE_COLS;
  const clickHead = (k) => setSort((s) => ({ key: k, dir: s.key === k ? -s.dir : k === "coin" ? 1 : -1 }));

  const toggleScreen = () => {
    const on = !screen;
    setScreen(on);
    setSort(on ? { key: "quality", dir: -1 } : { key: "apr", dir: -1 });
  };

  return (
    <>
      <div className="hero">
        <Cell k="Crops" v={agg.count} foot="live perp markets" />
        <Cell k="Median Yield" v={agg.medApr} accent foot="annualized, 1h basis" />
        <Cell k="Ripest Crop" v={agg.topApr} accent foot={agg.topCoin} />
        <Cell k="Field Size" v={agg.oi} foot="open interest, USD" />
      </div>

      <div className="eyebrow">Where To Plant</div>
      <MarketFinder markets={enriched} onPick={(c) => nav(`/coin/${c}`)} />

      <div className="eyebrow">{screen ? "Harvest-Ready Screen" : "The Fields"}</div>
      <div className="toolbar">
        <div className="toolbar-top">
          <button className={`btn ${screen ? "primary" : ""}`} onClick={toggleScreen}>
            {screening ? "Sorting the harvest…" : screen ? "◈ Harvest view: on" : "◈ Harvest-ready screen"}
          </button>
          <span className="count">{view.length} markets · {label(sort.key)} {sort.dir < 0 ? "↓" : "↑"}</span>
        </div>
        <div className="search-wrap">
          <input ref={searchRef} className="search" placeholder="Filter markets…  e.g. BTC" value={q} onChange={(e) => setQ(e.target.value)} />
          {q ? (
            <button className="search-clear" aria-label="Clear filter" onClick={() => setQ("")}>
              <svg width="14" height="14" viewBox="0 0 14 14" aria-hidden="true">
                <path d="M3 3 L11 11 M11 3 L3 11" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" />
              </svg>
            </button>
          ) : (
            <kbd className="kbd-hint">{IS_MAC ? "⌘F" : "Ctrl F"}</kbd>
          )}
        </div>
      </div>

      {err && <div className="err">Feed error: {err}</div>}
      {!rows && !err && <div className="loading">tilling the fields</div>}
      {screen && screening && <div className="loading">sizing up the {SCREEN_TOP_N} ripest crops</div>}

      {rows && view.length > 0 && (
        <DataTable cols={cols} rows={view} sort={sort} onSort={clickHead} onRowClick={(r) => nav(`/coin/${r.coin}`)} height={620} rowH={40} />
      )}
      {rows && view.length === 0 && !screening && (
        <div className="tbl-wrap">
          <div className="empty nomatch">
            <Sprout size={34} className="nomatch-sprout" />
            <div className="lg">{q ? `Nothing growing under "${q}"` : "This field's bare"}</div>
            <div>{q ? `No market ticker contains "${q.toUpperCase()}".` : "Try turning off the harvest view or adjusting filters."}</div>
            {(q || screen) && (
              <button className="btn" style={{ marginTop: 18 }} onClick={() => { setQ(""); if (screen) toggleScreen(); }}>
                {q ? "Clear search" : "Back to the fields"}
              </button>
            )}
          </div>
        </div>
      )}

      <p className="board-foot">
        {screen ? (
          `Quality = blended funding (current + 30d mean) × %positive × stability, with a penalty if funding is currently negative — a crop that just went sour won't rank as "ripe & steady." Top ${SCREEN_TOP_N} by yield scored. Sprout marks the ripest.`
        ) : (
          <>
            Positive funding = the crop pays you. Short-perp / long-spot, delta-neutral, harvest the APR above. vs CEX = HL funding minus the richest of Binance/Bybit. Sprout = high yield.{" "}
            <RefreshCountdown resetSignal={refreshTick} />.
          </>
        )}
      </p>
    </>
  );
}

const Pill = ({ v, text, big }) => (
  <span className={`pill ${v > 0 ? "pos" : v < 0 ? "neg" : "flat"}`} style={big ? { fontWeight: 600 } : undefined}>{text}</span>
);
const cls = (x) => (x > 0 ? "pos" : x < 0 ? "neg" : "flat");
const usdc = (x) => `$${compact(x)}`;
const symCell = (r) => (
  <div className="sym">
    <CoinIcon coin={r.coin} />
    <span className="nm">{r.coin}</span>
    {r.apr >= 30 && <Sprout size={13} className="ripe" title="Ripe — high funding yield" />}
    <span className="lev">{r.maxLeverage}×</span>
  </div>
);
const vsCexCell = (r) =>
  r.vsCex == null ? <span className="flat">—</span> : <span className={cls(r.vsCex)}>{signedPct(r.vsCex / 100, 1)}</span>;

const BASE_COLS = [
  { key: "coin", label: "Market", align: "left", fmt: symCell },
  { key: "mark", label: "Mark", w: "104px", hideSm: true, fmt: (r) => price(r.mark) },
  { key: "change24h", label: "24h", w: "88px", hideSm: true, fmt: (r) => <span className={cls(r.change24h)}>{signedPct(r.change24h)}</span> },
  { key: "funding", label: "Funding 1h", w: "104px", hideSm: true, fmt: (r) => <Pill v={r.funding} text={pct(r.funding, 4)} /> },
  { key: "apr", label: "Funding APR", w: "116px", fmt: (r) => <Pill v={r.funding} text={signedPct(r.apr / 100, 1)} big /> },
  { key: "vsCex", label: "vs CEX", w: "96px", fmt: vsCexCell },
  { key: "premium", label: "Premium", w: "96px", hide: true, fmt: (r) => <span className={cls(r.premium)}>{bps(r.premium)}</span> },
  { key: "openInterest", label: "OI", w: "92px", hide: true, fmt: (r) => usdc(r.openInterest) },
  { key: "dayVolume", label: "24h Vol", w: "100px", hide: true, fmt: (r) => usdc(r.dayVolume) },
];

const SCREEN_COLS = [
  { key: "coin", label: "Market", align: "left", fmt: symCell },
  { key: "apr", label: "Funding APR", w: "116px", fmt: (r) => <Pill v={r.funding} text={signedPct(r.apr / 100, 1)} big /> },
  { key: "posPct", label: "30d +ve", w: "96px", hideSm: true, fmt: (r) => (r.posPct == null ? "—" : <span className={r.posPct >= 60 ? "pos" : r.posPct < 40 ? "neg" : ""}>{r.posPct.toFixed(0)}%</span>) },
  { key: "stability", label: "Stability", w: "120px", hideSm: true, fmt: (r) => <StabilityMini v={r.stability} /> },
  { key: "vsCex", label: "vs CEX", w: "96px", hideSm: true, fmt: vsCexCell },
  { key: "quality", label: "Quality", w: "96px", fmt: (r) => (r.qscore == null ? "—" : <span className="acid">{Math.max(0, r.qscore).toFixed(0)}</span>) },
];

// Ticks the "refreshes in Ns" label down; resets when new data lands.
function RefreshCountdown({ resetSignal, period = 12 }) {
  const [n, setN] = useState(period);
  useEffect(() => { setN(period); }, [resetSignal, period]);
  useEffect(() => {
    const t = setInterval(() => setN((v) => Math.max(0, v - 1)), 1000);
    return () => clearInterval(t);
  }, []);
  return <>Refreshes in {n}s</>;
}

function StabilityMini({ v }) {
  if (v == null) return <span className="flat">—</span>;
  const p = Math.round(v * 100);
  const tone = v >= 0.66 ? "var(--acid)" : v >= 0.4 ? "var(--warn)" : "var(--neg)";
  return (
    <span className="stab" style={{ justifyContent: "flex-end" }}>
      <span className="stab-track" style={{ width: 48 }}><span className="stab-fill" style={{ width: `${p}%`, background: tone }} /></span>
    </span>
  );
}

const sortKey = (k) => (k === "quality" ? "qscore" : k);
const label = (k) =>
  ({ apr: "funding APR", quality: "quality", coin: "market", vsCex: "vs CEX", posPct: "30d +ve", stability: "stability" }[k] || k);

function Cell({ k, v, foot, accent }) {
  return (
    <div className="cell">
      <div className="k">{k}</div>
      <div className={`v ${accent ? "accent" : ""}`}>{v}</div>
      <div className="foot">{foot}</div>
    </div>
  );
}

function aggregate(rows) {
  if (!rows || !rows.length) return { count: "—", medApr: "—", topApr: "—", topCoin: "", oi: "—" };
  const aprs = rows.map((r) => r.apr).sort((a, b) => a - b);
  const med = aprs[Math.floor(aprs.length / 2)];
  const top = rows.reduce((m, r) => (r.apr > m.apr ? r : m));
  const oi = rows.reduce((s, r) => s + r.openInterest, 0);
  return {
    count: num(rows.length),
    medApr: `${med >= 0 ? "+" : ""}${num(med, 1)}%`,
    topApr: `${num(top.apr, 0)}%`,
    topCoin: top.coin,
    oi: `$${compact(oi)}`,
  };
}
