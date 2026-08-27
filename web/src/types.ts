// Shared domain models for the Hyperliquid funding terminal. These mirror the
// shapes the lib/ layer returns from the public API — typing them here gives
// the components real safety over the data they render.

export type Side = "long" | "short";
export type BookSide = "buy" | "sell";

// --- Markets ---------------------------------------------------------------
export interface Market {
  coin: string;
  maxLeverage: number;
  mark: number;
  oracle: number;
  mid: number;
  premium: number;
  funding: number; // hourly rate, decimal
  openInterest: number; // USD notional
  dayVolume: number;
  change24h: number; // ratio
  isDelisted: boolean;
}

// --- Order book ------------------------------------------------------------
export interface Level {
  px: number;
  sz: number;
  n?: number;
}
export interface Book {
  bids: Level[];
  asks: Level[];
}

// --- Time series -----------------------------------------------------------
export interface FundingPoint {
  time: number; // unix seconds
  funding: number;
  premium: number;
}
export interface Candle {
  time: number;
  open: number;
  high: number;
  low: number;
  close: number;
  value: number;
}

// --- Accounts & positions --------------------------------------------------
export interface Position {
  coin: string;
  size: number; // signed
  side: Side;
  entryPx: number;
  notional: number;
  unrealizedPnl: number;
  returnOnEquity: number;
  leverage: number | null;
  liquidationPx: number;
  fundingSincePaid: number;
}
export interface SpotBalance {
  coin: string;
  total: number;
}
export interface Account {
  accountValue: number;
  totalNotional: number;
  totalMarginUsed: number;
  withdrawable: number;
  positions: Position[];
  spotBalances: SpotBalance[];
}
// Lean per-wallet position, for aggregating the top 100.
export interface LeanPosition {
  coin: string;
  side: Side;
  notional: number;
}
export interface FundingPayment {
  time: number;
  coin: string;
  usdc: number;
  rate: number;
}

// --- Basis math results ----------------------------------------------------
export interface Fill {
  mid: number;
  avgPx: number;
  worstPx: number;
  baseSize: number;
  filledUsd: number;
  requestedUsd: number;
  slippageBps: number;
  levelsUsed: number;
  bookDepthUsd: number;
  pctOfBook: number;
  exhausted: boolean;
  shortfallUsd: number;
}
export interface Breakeven {
  cost: number;
  intervals: number;
  hours: number;
}
export interface FundingWindowsResult {
  h4: number | null;
  h24: number | null;
  d7: number | null;
}
export interface FundingStatsResult {
  meanApr: number;
  stdApr: number;
  posPct: number;
  stability: number;
  samples: number;
}
export interface VenueRate {
  venue: string;
  raw: string;
  ratePerInterval: number;
  intervalHours: number;
  apr: number;
  nextFundingTime: number;
}
export interface CexComparison {
  hlApr: number;
  cexApr: number;
  cexVenue: string;
  spread: number;
}

// --- Top-100 leaderboard + sentiment analysis ------------------------------
export interface TopWallet {
  address: string;
  name?: string;
  av: number; // account value
  pnlDay: number;
  positions?: number | null; // filled in after analysis
}
export interface CoinSentiment {
  coin: string;
  holders: number;
  longCount: number;
  shortCount: number;
  net: number;
}
export interface TopAnalysis {
  analyzed: number;
  withPositions: number;
  longPct: number;
  totalN: number;
  mostHeld: { coin: string; holders: number } | null;
  coins: CoinSentiment[];
  byWallet: Record<string, number>;
}
