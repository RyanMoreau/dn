import { useState } from "react";
import { getMarkets } from "../lib/hyperliquid.js";
import { useVisiblePolling } from "../lib/usePolling.js";
import { fundingApr } from "../lib/format.js";
import type { Market } from "../types";

// Top-rail marquee of STRATEGY metrics, not price action. For a funding
// harvester the signal is funding APR (short collects it when positive), so
// that's what scrolls — plus the live median carry as the lead stat.
const WATCH = ["BTC", "ETH", "SOL", "HYPE", "BNB", "AVAX", "ARB", "DOGE"];

export default function Ticker() {
  const [rows, setRows] = useState<Market[]>([]);
  const [med, setMed] = useState<number | null>(null);
  useVisiblePolling(
    () =>
      getMarkets()
        .then((m) => {
          setRows(m.filter((x) => WATCH.includes(x.coin)));
          const aprs = m.map((x) => fundingApr(x.funding)).sort((a, b) => a - b);
          setMed(aprs[Math.floor(aprs.length / 2)]);
        })
        .catch(() => {}),
    15000
  );

  if (!rows.length) return <span className="tick" style={{ color: "var(--ink-3)" }}>connecting to hyperliquid…</span>;

  const lead = med != null ? (
    <span className="tick" key="med">
      <b>MEDIAN CARRY</b>{" "}
      <span className={med >= 0 ? "pos" : "neg"}>{med >= 0 ? "+" : ""}{med.toFixed(1)}% APR</span>
    </span>
  ) : null;

  const items = [...rows, ...rows]; // duplicate for seamless loop
  return (
    <div className="rail-marquee">
      {lead}
      {items.map((r, i) => {
        const apr = fundingApr(r.funding);
        return (
          <span className="tick" key={i}>
            <b>{r.coin}</b>{" "}
            <span className={apr > 0 ? "pos" : apr < 0 ? "neg" : "flat"}>
              {apr >= 0 ? "+" : ""}{apr.toFixed(1)}%
            </span>
            <span style={{ color: "var(--ink-3)" }}> APR</span>
          </span>
        );
      })}
    </div>
  );
}
