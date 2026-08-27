// Delta-neutral / basis-trade math. Pure functions, no I/O.
import type {
  Book,
  BookSide,
  FundingPoint,
  Fill,
  Breakeven,
  FundingWindowsResult,
  FundingStatsResult,
  VenueRate,
  CexComparison,
} from "../types";

// Intervals per year for each venue's funding cadence.
const YEAR_HOURS = 24 * 365;
export const intervalsPerYear = (hours: number) => YEAR_HOURS / hours;

// Annualize a per-interval funding rate given that venue's interval (hours).
// HL is 1h, Binance/Bybit are 8h — you MUST normalize by interval before
// comparing venues, or hourly HL looks 8x smaller than it is.
export function annualize(ratePerInterval: number, intervalHours: number): number {
  return ratePerInterval * intervalsPerYear(intervalHours) * 100; // %
}

// --- Order book absorption -------------------------------------------------
// Walk the book for a target USD notional. side: "buy" lifts asks (go long),
// "sell" hits bids (go short). Returns fill quality + whether the visible
// book can absorb it.
export function absorb(book: Book, side: BookSide, targetUsd: number): Fill {
  const levels = side === "buy" ? book.asks : book.bids;
  const bestAsk = book.asks[0]?.px ?? 0;
  const bestBid = book.bids[0]?.px ?? 0;
  const mid = bestAsk && bestBid ? (bestAsk + bestBid) / 2 : bestAsk || bestBid;

  let filledUsd = 0;
  let baseSize = 0;
  let levelsUsed = 0;
  let worstPx = mid;

  for (const lvl of levels) {
    if (filledUsd >= targetUsd) break;
    const lvlUsd = lvl.px * lvl.sz;
    const need = targetUsd - filledUsd;
    const takeUsd = Math.min(need, lvlUsd);
    const takeBase = takeUsd / lvl.px;
    filledUsd += takeUsd;
    baseSize += takeBase;
    worstPx = lvl.px;
    levelsUsed++;
  }

  const bookDepthUsd = levels.reduce((s, l) => s + l.px * l.sz, 0);
  const avgPx = baseSize > 0 ? filledUsd / baseSize : mid;
  // slippage is signed against mid: positive = paid up (buy) / sold down (sell)
  const slip = side === "buy" ? (avgPx - mid) / mid : (mid - avgPx) / mid;
  const exhausted = filledUsd < targetUsd - 1;

  return {
    mid,
    avgPx,
    worstPx,
    baseSize,
    filledUsd,
    requestedUsd: targetUsd,
    slippageBps: slip * 1e4,
    levelsUsed,
    bookDepthUsd,
    pctOfBook: bookDepthUsd ? (Math.min(filledUsd, bookDepthUsd) / bookDepthUsd) * 100 : 0,
    exhausted,
    shortfallUsd: exhausted ? targetUsd - filledUsd : 0,
  };
}

// How much USD notional you can move staying under a slippage budget (bps).
export function depthWithin(book: Book, side: BookSide, bps: number): number {
  const levels = side === "buy" ? book.asks : book.bids;
  const bestAsk = book.asks[0]?.px ?? 0;
  const bestBid = book.bids[0]?.px ?? 0;
  const mid = bestAsk && bestBid ? (bestAsk + bestBid) / 2 : bestAsk || bestBid;
  const limit = side === "buy" ? mid * (1 + bps / 1e4) : mid * (1 - bps / 1e4);
  let usd = 0;
  for (const lvl of levels) {
    const past = side === "buy" ? lvl.px > limit : lvl.px < limit;
    if (past) break;
    usd += lvl.px * lvl.sz;
  }
  return usd;
}

// --- Fee break-even --------------------------------------------------------
// Round-trip cost of putting on + taking off a delta-neutral pair, expressed
// as how many funding intervals of carry it takes to recoup.
export function breakeven({ fundingPerInterval, intervalHours, takerFee = 0.00035, legs = 2, roundTrip = true }: { fundingPerInterval: number; intervalHours: number; takerFee?: number; legs?: number; roundTrip?: boolean }): Breakeven {
  // entry + exit, both legs, taker each side
  const cost = takerFee * legs * (roundTrip ? 2 : 1);
  if (fundingPerInterval <= 0) return { cost, intervals: Infinity, hours: Infinity };
  const intervals = cost / fundingPerInterval;
  return { cost, intervals, hours: intervals * intervalHours };
}

// Average realized funding over trailing windows, annualized % — the "is the
// carry rising or fading" trend (4h / 24h / 7d), like old Monnbot's 1H/4H/1D.
export function fundingWindows(history: FundingPoint[] | null | undefined): FundingWindowsResult | null {
  if (!history || !history.length) return null;
  const now = history[history.length - 1].time;
  const avg = (hrs) => {
    const cutoff = now - hrs * 3600;
    const pts = history.filter((h) => h.time >= cutoff);
    if (!pts.length) return null;
    const mean = pts.reduce((s, h) => s + h.funding, 0) / pts.length;
    return mean * YEAR_HOURS * 100;
  };
  return { h4: avg(4), h24: avg(24), d7: avg(24 * 7) };
}

// --- Funding stability from history ---------------------------------------
export function fundingStats(history: FundingPoint[] | null | undefined): FundingStatsResult | null {
  if (!history || !history.length) return null;
  const rates = history.map((h) => h.funding);
  const n = rates.length;
  const mean = rates.reduce((a, b) => a + b, 0) / n;
  const variance = rates.reduce((a, b) => a + (b - mean) ** 2, 0) / n;
  const std = Math.sqrt(variance);
  const posPct = (rates.filter((r) => r > 0).length / n) * 100;
  return {
    meanApr: mean * YEAR_HOURS * 100,
    stdApr: std * YEAR_HOURS * 100,
    posPct,
    // simple stability score: mean / dispersion, clamped 0..1
    stability: std > 0 ? Math.max(0, Math.min(1, Math.abs(mean) / (Math.abs(mean) + std))) : 1,
    samples: n,
  };
}

// Harvest quality for a short-funding position. Blends CURRENT funding with
// the 30d mean so a live sign-flip drags the score down — you don't want to
// enter a "great 30d carry" that just flipped negative and will bleed before
// break-even. Weighted toward current (0.6) since that's what you collect now.
export function qualityScore({ currentApr, meanApr, posPct, stability }: { currentApr: number; meanApr: number; posPct: number; stability: number }): number {
  const blended = 0.6 * currentApr + 0.4 * meanApr;
  const signPenalty = currentApr > 0 ? 1 : 0.1; // flipped negative -> crushed
  return blended * (posPct / 100) * stability * signPenalty;
}

// --- Cross-venue funding (from HL predictedFundings) ----------------------
// Returns [{venue, apr, ratePerInterval, intervalHours, nextFundingTime}]
// annualized so venues with different cadences are comparable.
// HL funding vs the best CEX venue, annualized. Positive spread = HL pays
// more than any CEX, so you short HL and hedge/long on the CEX.
export function cexComparison(entry: any): CexComparison | null {
  const rows = venueFunding(entry);
  const hl = rows.find((r) => r.raw === "HlPerp");
  const cex = rows.filter((r) => r.raw !== "HlPerp").sort((a, b) => b.apr - a.apr)[0];
  if (!hl || !cex) return null;
  return { hlApr: hl.apr, cexApr: cex.apr, cexVenue: cex.venue, spread: hl.apr - cex.apr };
}

const VENUE_LABEL = { HlPerp: "Hyperliquid", BinPerp: "Binance", BybitPerp: "Bybit" };
export function venueFunding(entry: any): VenueRate[] {
  if (!entry) return [];
  return entry
    .map(([venue, info]) => {
      if (!info) return null;
      const rate = parseFloat(info.fundingRate);
      const hrs = info.fundingIntervalHours || 8;
      return {
        venue: VENUE_LABEL[venue] || venue,
        raw: venue,
        ratePerInterval: rate,
        intervalHours: hrs,
        apr: annualize(rate, hrs),
        nextFundingTime: info.nextFundingTime,
      };
    })
    .filter(Boolean)
    .sort((a, b) => b.apr - a.apr);
}
