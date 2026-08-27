import { Link } from "react-router-dom";

// Plain-language primer: what the carry trade is, the words you'll see, and how
// to actually drive the terminal. No jargon assumed.
export default function Guide() {
  return (
    <div className="guide">
      <div className="detail-head">
        <div className="coin-title">
          <span className="big">How to use this dApp</span>
        </div>
        <p className="guide-lead">
          MONN·BOT helps you collect <span className="hl">funding</span> on Hyperliquid without
          betting on price. Here's the idea, the words you'll run into, and how to drive the terminal.
        </p>
      </div>

      <div className="eyebrow">The idea · delta-neutral carry</div>
      <div className="card">
        <div className="guide-body">
          <p>
            Perpetual futures charge a small recurring fee called <b>funding</b>. When more traders are
            long, longs pay shorts; when more are short, shorts pay longs. Hold a position on the side
            that <i>gets paid</i> and that funding drips into your account.
          </p>
          <p>
            The catch: you're still exposed to the coin's price. A <span className="hl">delta-neutral</span>{" "}
            trade cancels that — you take the funding-collecting side on the perp and an equal, opposite
            hedge (spot, or the same coin on another venue). Price moves wash out between the two legs, and
            you keep the funding. That steady, market-neutral yield is the <b>carry</b>.
          </p>
          <p>
            Because the price risk is hedged, the edge isn't a bet on direction — it's a yield you harvest
            for as long as funding stays on your side.
          </p>
        </div>
      </div>

      <div className="eyebrow">The words</div>
      <div className="card">
        <div className="guide-term"><span className="t">Funding rate</span><span className="d">The hourly fee between longs and shorts. <span className="pos">Positive</span> → shorts get paid; <span className="neg">negative</span> → longs get paid. Shown annualized so you can read it like a yield.</span></div>
        <div className="guide-term"><span className="t">Delta-neutral</span><span className="d">Equal long and short exposure, so your P&amp;L doesn't move with price — only the funding does.</span></div>
        <div className="guide-term"><span className="t">Carry</span><span className="d">The funding you collect for holding that neutral position over time. The whole point.</span></div>
        <div className="guide-term"><span className="t">Spread</span><span className="d">The gap between one coin's funding on two venues. Short where it's highest, long where it's lowest, pocket the difference.</span></div>
        <div className="guide-term"><span className="t">Book depth</span><span className="d">How much size the order book absorbs before your fill price slips. It sets how big you can safely go.</span></div>
        <div className="guide-term"><span className="t">Break-even</span><span className="d">How many hours of funding it takes to cover the round-trip fees of getting in and out. Under that, you're paying to play.</span></div>
      </div>

      <div className="eyebrow">Driving the terminal</div>
      <div className="card">
        <div className="guide-term"><span className="t">Market Finder</span><span className="d">Enter your size, pick a direction, and it walks the real order book — so the ranking reflects what <i>your</i> size actually fills at, not just the headline rate.</span></div>
        <div className="guide-term"><span className="t">Funding Board</span><span className="d">Every market ranked by annualized funding. <span className="pos">Green</span> pays shorts, <span className="neg">red</span> pays longs. Flip <b>Stable-carry screen</b> for rates that have held up over 30 days, or <b>Advanced</b> for the 4h/24h/7d trend.</span></div>
        <div className="guide-term"><span className="t">Coin page</span><span className="d">The full setup for one market: which side to take, the funding trend and stability, the cross-venue spread, the live order book, and a size calculator that grades your fill.</span></div>
        <div className="guide-term"><span className="t">Positions</span><span className="d">Paste any wallet (or connect one) to read its open book — read-only, no keys. Browse the top 100 to see crowd positioning: crowded longs push funding positive, which is exactly the side you'd short to collect.</span></div>
      </div>

      <div className="eyebrow">A typical flow</div>
      <div className="card">
        <ol className="guide-steps">
          <li>Set your size in the Market Finder and hit <b>Find markets</b>.</li>
          <li>Open a top result — check the funding trend and 30-day stability.</li>
          <li>Read the order book and size calculator to confirm it absorbs your size cleanly, above break-even.</li>
          <li>Take the funding side on the perp and hedge the opposite leg to go delta-neutral.</li>
          <li>Collect funding — and watch the board so you exit if the rate fades or flips.</li>
        </ol>
      </div>

      <p className="board-foot">
        Read-only and non-custodial — the browser talks straight to Hyperliquid's public API; nothing is
        signed here. This is a research tool, not financial advice.{" "}
        <Link to="/" className="hl">Open the funding board →</Link>
      </p>
    </div>
  );
}
