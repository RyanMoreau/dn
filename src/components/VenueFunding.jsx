import { venueFunding } from "../lib/basis.js";
import { signedPct } from "../lib/format.js";

// Cross-venue funding, annualized so different cadences compare. The spread
// between the best-paying short venue and cheapest long venue is the
// cross-exchange funding arb. `extra` merges in venues sourced outside HL's
// predictedFundings (e.g. dYdX).
export default function VenueFunding({ entry, extra = [] }) {
  const rows = [...venueFunding(entry), ...extra].sort((a, b) => b.apr - a.apr);
  if (!rows.length) return <div className="loading">loading venues</div>;

  const best = rows[0];
  const worst = rows[rows.length - 1];
  const spread = best.apr - worst.apr;

  return (
    <div>
      {rows.map((v, i) => (
        <div className="venue-row" key={v.raw}>
          <span className="venue-name">
            {i === 0 && <span className="crown">▲</span>}
            {v.venue}
          </span>
          <span className="venue-int">{v.intervalHours}h</span>
          <span className={`venue-apr ${v.apr > 0 ? "pos" : v.apr < 0 ? "neg" : "flat"}`}>
            {signedPct(v.apr / 100, 1)}
          </span>
        </div>
      ))}
      {rows.length > 1 && (
        <div className="venue-spread">
          <span className="k">Cross-venue spread</span>
          <span className="v acid">{spread.toFixed(1)}% APR</span>
        </div>
      )}
      <p className="calc-foot">
        Short where funding is highest ({best.venue}), long/hedge where it's lowest ({worst.venue}). All annualized by each venue's own interval.
      </p>
    </div>
  );
}
