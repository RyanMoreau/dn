import { useEffect, useMemo, useState } from "react";
import { absorb, depthWithin } from "../lib/basis.js";
import { usd, price, compact, num } from "../lib/format.js";
import Tip from "./Tip.jsx";
import type { BookSide } from "../types";

const PRESETS = [1000, 10000, 50000, 250000];

// "Can the book absorb this size?" — walks the live book for a target notional
// and grades the fill in plain language. side buy = go long (lift asks),
// sell = go short (hit bids). defaultSide pre-selects the profitable harvest
// direction for this market.
export default function SizeCalculator({ coin, book, defaultSide }) {
  const [size, setSize] = useState<number | string>(10000);
  const [side, setSide] = useState<BookSide>(defaultSide || "sell");
  useEffect(() => { if (defaultSide) setSide(defaultSide); }, [defaultSide]);

  const r = useMemo(() => (book ? absorb(book, side, Number(size) || 0) : null), [book, side, size]);
  const within = useMemo(
    () => (book ? { b5: depthWithin(book, side, 5), b10: depthWithin(book, side, 10), b25: depthWithin(book, side, 25) } : null),
    [book, side]
  );

  if (!book || !r || !within) return <div className="loading">loading book</div>;

  const grade = r.exhausted ? "over" : r.slippageBps <= 5 ? "clean" : r.slippageBps <= 20 ? "ok" : "heavy";
  const gradeText = { clean: "FILLS EASILY", ok: "FILLS OK", heavy: "MOVES THE PRICE", over: "TOO BIG FOR THIS BOOK" }[grade];
  const gradeTone = grade === "clean" || grade === "ok" ? "pos" : "neg";
  const filled = r.requestedUsd - r.shortfallUsd;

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
        {r.exhausted && <span className="sub"> · only {usd(filled, 0)} of your {usd(r.requestedUsd, 0)} fits</span>}
      </div>

      <div className="kv"><span className="k">Average fill price</span><span className="v num">{price(r.avgPx)}</span></div>
      <div className="kv">
        <span className="k">
          <Tip text="How much worse than the fair mid-price you'd fill. Lower is better — it's the hidden cost of trading size.">Slippage</Tip>
        </span>
        <span className={`v num ${r.slippageBps <= 5 ? "pos" : r.slippageBps <= 20 ? "" : "neg"}`}>{num(r.slippageBps / 100, 3)}%</span>
      </div>
      <div className="kv"><span className="k">Worst fill price</span><span className="v num">{price(r.worstPx)}</span></div>
      <div className="kv"><span className="k">You'd trade</span><span className="v num">{num(r.baseSize, 4)} {coin}</span></div>
      <div className="kv"><span className="k">Book depth used</span><span className="v num">{r.levelsUsed} level{r.levelsUsed === 1 ? "" : "s"} · {num(r.pctOfBook, 0)}% of the book</span></div>

      <div className="depth-note">
        How much you can trade before moving the price:&nbsp;
        under <b>0.05%</b> {usd(within.b5, 0)} · <b>0.10%</b> {usd(within.b10, 0)} · <b>0.25%</b> {usd(within.b25, 0)}
      </div>
      <p className="calc-foot">
        This is the perp side only — on a delta-neutral trade you'd do the same on the other leg. Live book, top 20 levels, refreshes every 4s.
      </p>
    </div>
  );
}
