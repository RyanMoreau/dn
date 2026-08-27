import { useState } from "react";

// Crypto icon CDN with a graceful mono fallback to the ticker's first chars.
export default function CoinIcon({ coin }) {
  const [ok, setOk] = useState(true);
  const c = coin.toLowerCase().replace(/^k/, ""); // kPEPE -> pepe, etc.
  const src = `https://cdn.jsdelivr.net/gh/atomiclabs/cryptocurrency-icons@07fd63a0b662ed99c8ad870ee9227b8ef5e11630/128/color/${c}.png`;
  return (
    <span className="ic">
      {ok ? (
        <img src={src} alt="" loading="lazy" onError={() => setOk(false)} />
      ) : (
        coin.slice(0, 3)
      )}
    </span>
  );
}
