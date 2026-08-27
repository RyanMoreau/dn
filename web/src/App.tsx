import { Routes, Route, NavLink, useLocation } from "react-router-dom";
import { useEffect, useState } from "react";
import Market from "./pages/Market.jsx";
import Coin from "./pages/Coin.jsx";
import Wallet from "./pages/Wallet.jsx";
import Guide from "./pages/Guide.jsx";
import Ticker from "./components/Ticker.jsx";

// Reset scroll on every route change — otherwise clicking a coin from the
// middle of the funding board lands you mid-page on the coin detail.
function ScrollToTop() {
  const { pathname } = useLocation();
  useEffect(() => {
    window.scrollTo(0, 0);
  }, [pathname]);
  return null;
}

export default function App() {
  return (
    <div className="app">
      <ScrollToTop />
      <div className="rail">
        <span className="live">
          <span className="dot" /> LIVE
        </span>
        <div style={{ flex: 1, minWidth: 0, overflow: "hidden", position: "relative" }}>
          <Ticker />
        </div>
        <LocalClock />
      </div>

      <header className="head">
        <div className="wrap" style={{ display: "flex", alignItems: "center", justifyContent: "space-between" }}>
          <NavLink to="/" className="brand">
            <span className="mark">MONN<span>·</span>BOT</span>
            <span className="sub">Hyperliquid Funding Terminal</span>
          </NavLink>
          <nav className="nav">
            <NavLink to="/" end className={({ isActive }) => (isActive ? "on" : "")}>Markets</NavLink>
            <NavLink to="/wallet" className={({ isActive }) => (isActive ? "on" : "")}>Positions</NavLink>
            <NavLink to="/guide" className={({ isActive }) => (isActive ? "on" : "")}>Guide</NavLink>
          </nav>
        </div>
      </header>

      <main className="wrap" style={{ flex: 1 }}>
        <Routes>
          <Route path="/" element={<Market />} />
          <Route path="/coin/:coin" element={<Coin />} />
          <Route path="/wallet" element={<Wallet />} />
          <Route path="/wallet/:address" element={<Wallet />} />
          <Route path="/guide" element={<Guide />} />
        </Routes>
      </main>

      <Footer />
    </div>
  );
}

function Footer() {
  return (
    <div className="wrap">
      <div className="foot-bar">
        <span>
          <a href="https://github.com/RyanMoreau/dn">MONNBOT</a> · by RyanMoreau · delta-neutral funding & basis terminal
        </span>
        <span>
          Read-only · non-custodial · not financial advice
        </span>
      </div>
    </div>
  );
}

// Local time in the rail, with a hover tooltip spelling out the UTC offset.
function LocalClock() {
  const [t, setT] = useState(fmtClock());
  useEffect(() => {
    const id = setInterval(() => setT(fmtClock()), 1000);
    return () => clearInterval(id);
  }, []);
  return (
    <span className="clock" tabIndex={0}>
      {t.time} <span className="clock-tz">{t.tz}</span>
      <span className="tip-pop" role="tooltip">
        {t.offset} · {t.zone}
        <br />
        {t.utc} UTC
      </span>
    </span>
  );
}

function fmtClock() {
  const d = new Date();
  const time = d.toLocaleTimeString([], { hour12: false });
  const off = -d.getTimezoneOffset(); // minutes east of UTC
  const sign = off >= 0 ? "+" : "-";
  const ah = String(Math.floor(Math.abs(off) / 60)).padStart(2, "0");
  const am = String(Math.abs(off) % 60).padStart(2, "0");
  const offset = `UTC${sign}${ah}:${am}`;
  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
  // locale-aware tz label (EDT / GMT+1 / …), robustly extracted
  const parts = new Intl.DateTimeFormat(undefined, { timeZoneName: "short" }).formatToParts(d);
  const tz = parts.find((p) => p.type === "timeZoneName")?.value || "";
  const utc = d.toISOString().slice(11, 19);
  return { time, tz, offset, zone, utc };
}
