import { venueFunding } from "../lib/basis.js";
import { signedPct } from "../lib/format.js";

// Each exchange's funding for this coin, annualized so they compare. Highest =
// short there, lowest = long there; the gap is what a delta-neutral trade
// across the two nets. `extra` merges in venues outside HL's predictedFundings
// (e.g. dYdX).
export default function VenueFunding({ entry, extra = [] }) {
  const rows = [...venueFunding(entry), ...extra].sort((a, b) => b.apr - a.apr);
  if (!rows.length) return <div className="loading">loading venues</div>;

  const best = rows[0];
  const worst = rows[rows.length - 1];
  const spread = best.apr - worst.apr;
  const many = rows.length > 1;

  return (
    <div>
      <p className="venue-intro">
        Each exchange's funding for this coin, per year. Short where it's highest, long where it's lowest — you pocket the gap.
      </p>
      {rows.map((v, i) => (
        <div className="venue-row" key={v.raw}>
          <span className="venue-name">
            {v.venue}
            {many && i === 0 && <span className="tag short">short here</span>}
            {many && i === rows.length - 1 && <span className="tag long">long here</span>}
          </span>
          <span className="venue-int">{v.intervalHours}h</span>
          <span className={`venue-apr ${v.apr > 0 ? "pos" : v.apr < 0 ? "neg" : "flat"}`}>{signedPct(v.apr / 100, 1)}</span>
        </div>
      ))}
      {many && (
        <div className="venue-spread">
          <span className="k">Short {best.venue}, long {worst.venue}</span>
          <span className="v acid">nets +{spread.toFixed(1)}%/yr</span>
        </div>
      )}
      <p className="calc-foot">Positive funding pays shorts; negative pays longs. All annualized by each venue's own interval.</p>
    </div>
  );
}
