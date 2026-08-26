// Dependency-free SVG sparkline. Colored by net direction of the series.
export default function Sparkline({ data, w = 88, h = 24, stroke }) {
  if (!data || data.length < 2) return <svg className="spark" width={w} height={h} />;
  const min = Math.min(...data);
  const max = Math.max(...data);
  const span = max - min || 1;
  const step = w / (data.length - 1);
  const y = (v) => h - 2 - ((v - min) / span) * (h - 4);
  const d = data.map((v, i) => `${i ? "L" : "M"}${(i * step).toFixed(1)},${y(v).toFixed(1)}`).join("");
  const up = data[data.length - 1] >= data[0];
  const color = stroke || (up ? "var(--acid)" : "var(--neg)");
  return (
    <svg className="spark" width={w} height={h} viewBox={`0 0 ${w} ${h}`}>
      <path d={d} fill="none" stroke={color} strokeWidth="1.3" strokeLinejoin="round" strokeLinecap="round" />
    </svg>
  );
}
