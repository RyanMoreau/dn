// Night-field at the page bottom: smooth dark hills (SVG) with clean emoji
// farm props dotted along them. Fixed, subtle, non-interactive.
const PROPS = [
  { e: "🌾", left: "7%", bottom: 30, size: 24 },
  { e: "🐔", left: "13%", bottom: 24, size: 20 },
  { e: "🚜", left: "24%", bottom: 26, size: 30 },
  { e: "🌻", left: "40%", bottom: 34, size: 22 },
  { e: "🌾", left: "52%", bottom: 30, size: 26 },
  { e: "🐑", left: "62%", bottom: 24, size: 22 },
  { e: "🏡", left: "82%", bottom: 30, size: 40 },
  { e: "🌾", left: "94%", bottom: 26, size: 24 },
];

export default function FarmScene() {
  return (
    <div className="farm-scene" aria-hidden="true">
      <svg className="hills" viewBox="0 0 1440 170" preserveAspectRatio="xMidYMax slice">
        <path d="M0 92 C 240 62 420 98 660 86 C 900 74 1080 106 1440 80 L1440 170 L0 170 Z" fill="#13211a" />
        <path d="M0 130 C 260 106 520 140 760 128 C 1040 114 1240 142 1440 124 L1440 170 L0 170 Z" fill="#1b3121" />
      </svg>
      <div className="farm-props">
        {PROPS.map((p, i) => (
          <span key={i} style={{ left: p.left, bottom: p.bottom, fontSize: p.size }}>{p.e}</span>
        ))}
      </div>
    </div>
  );
}
