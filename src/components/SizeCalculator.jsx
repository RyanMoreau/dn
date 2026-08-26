import { useMemo, useState } from "react";
import { absorb, depthWithin } from "../lib/basis.js";
import { usd, price, compact, num } from "../lib/format.js";
import Tip from "./Tip.jsx";

const PRESETS = [1000, 10000, 50000, 250000];

// "Can the book absorb this size?" — walks the live book for a target notional
// and grades the fill. side buy = go long (lift asks), sell = go short (hit bids).
export default function SizeCalculator({ coin, book }) {
  const [size, setSize] = useState(10000);
  const [side, setSide] = useState("sell"); // short-perp is the default harvest leg

  const r = useMemo(() => (book ? absorb(book, side, Number(size) || 0) : null), [book, side, size]);
  const within = useMemo(
    () => (book ? { b5: depthWithin(book, side, 5), b10: depthWithin(book, side, 10), b25: depthWithin(book, side, 25) } : null),
    [book, side]
  );

  if (!book) return <div className="loading">loading book</div>;

  const grade = r.exhausted ? "over" : r.slippageBps <= 5 ? "clean" : r.slippageBps <= 20 ? "ok" : "heavy";
  const gradeText = { clean: "ABSORBS CLEAN", ok: "ABSORBS", heavy: "HEAVY IMPACT", over: "EXCEEDS BOOK" }[grade];
  const gradeTone = grade === "clean" || grade === "ok" ? "pos" : "neg";

  return (
    <div>
      <div className="calc-controls">
        <div className="seg">
          <button className={`dir-short ${side === "sell" ? "on" : ""}`} onClick={() => setSide("sell")}>Short (sell)</button>
          <button className={`dir-long ${side === "buy" ? "on" : ""}`} onClick={() => setSide("buy")}>Long (buy)</button>
        </div>
        <div className="calc-input">
          <span className="pfx">$</span>
          <input type="number" value={size} min="0" step="1000" onChange={(e) => setSize(e.target.value)} />
        </div>
      </div>
      <div className="presets">
        {PRESETS.map((p) => (
          <button key={p} className={Number(size) === p ? "on" : ""} onClick={() => setSize(p)}>${compact(p)}</button>
        ))}
      </div>

      <div className={`verdict ${gradeTone}`}>
        <span className="dot2" />
        {gradeText}
        {r.exhausted && <span className="sub"> · short {usd(r.shortfallUsd, 0)} of ${compact(r.requestedUsd)}</span>}
      </div>

      <div className="kv"><span className="k">Avg fill</span><span className="v num">{price(r.avgPx)}</span></div>
      <div className="kv"><span className="k">Slippage vs mid</span>
        <span className={`v num ${r.slippageBps <= 5 ? "pos" : r.slippageBps <= 20 ? "" : "neg"}`}>
          {num(r.slippageBps / 100, 3)}% <Tip text="basis points — 1 bp = 0.01%. It's how traders quote small price moves."><span className="dim-unit">({num(r.slippageBps, 1)} bp)</span></Tip>
        </span>
      </div>
      <div className="kv"><span className="k">Worst price</span><span className="v num">{price(r.worstPx)}</span></div>
      <div className="kv"><span className="k">Base size</span><span className="v num">{num(r.baseSize, 4)} {coin}</span></div>
      <div className="kv"><span className="k">Levels consumed</span><span className="v num">{r.levelsUsed} · {num(r.pctOfBook, 0)}% of visible book</span></div>

      <div className="depth-note">
        Size you can move for under&nbsp;
        <b>0.05%</b> {usd(within.b5, 0)} · <b>0.10%</b> {usd(within.b10, 0)} · <b>0.25%</b> {usd(within.b25, 0)} slippage
      </div>
      <p className="calc-foot">
        Perp leg only — on a delta-neutral pair you'd walk the spot (or hedge-venue) book the same way. Book is 20 levels, refreshes 4s.
      </p>
    </div>
  );
}
