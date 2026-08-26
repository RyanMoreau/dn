import { Routes, Route, NavLink, useLocation } from "react-router-dom";
import { useEffect, useState } from "react";
import Market from "./pages/Market.jsx";
import Coin from "./pages/Coin.jsx";
import Wallet from "./pages/Wallet.jsx";
import Ticker from "./components/Ticker.jsx";
import Sprout from "./components/Sprout.jsx";
import FarmScene from "./components/FarmScene.jsx";
import CowFollower from "./components/CowFollower.jsx";

export default function App() {
  return (
    <div className="app">
      <FarmScene />
      <CowFollower />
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
            <Sprout size={22} className="brand-sprout" />
            <span className="mark">MONN<span>·</span>BOT</span>
            <span className="sub">Funding Farm</span>
          </NavLink>
          <nav className="nav">
            <NavLink to="/" end className={({ isActive }) => (isActive ? "on" : "")}>Markets</NavLink>
            <NavLink to="/wallet" className={({ isActive }) => (isActive ? "on" : "")}>Positions</NavLink>
            <a href="https://github.com/RyanMoreau/monnbot" target="_blank" rel="noreferrer">Source</a>
          </nav>
        </div>
      </header>

      <main className="wrap" style={{ flex: 1 }}>
        <Routes>
          <Route path="/" element={<Market />} />
          <Route path="/coin/:coin" element={<Coin />} />
          <Route path="/wallet" element={<Wallet />} />
          <Route path="/wallet/:address" element={<Wallet />} />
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
          <a href="https://github.com/RyanMoreau/monnbot">MONNBOT</a> · a funding farm for delta-neutral yield · revived from FTX days
        </span>
        <span>
          Read-only · non-custodial · fields:{" "}
          <a href="https://hyperliquid.xyz" target="_blank" rel="noreferrer">Hyperliquid</a> + dYdX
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
