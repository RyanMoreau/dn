// The funding harvester's core math + display helpers.
// All number/currency formatting follows the USER'S browser locale (grouping,
// decimal mark, currency placement) — `L` is their preferred locale, or
// undefined to let the runtime pick the default.
const L = typeof navigator !== "undefined" && navigator.language ? navigator.language : undefined;

export const HOURS_PER_YEAR = 24 * 365;

// Hourly funding rate (decimal) -> annualized %. The headline yield.
export function fundingApr(hourlyRate) {
  return hourlyRate * HOURS_PER_YEAR * 100;
}

const nf = (n, opts) => n.toLocaleString(L, opts);

export function pct(x, dp = 3) {
  if (x == null || !Number.isFinite(x)) return "—";
  return `${nf(x * 100, { minimumFractionDigits: dp, maximumFractionDigits: dp })}%`;
}

export function signedPct(x, dp = 2) {
  if (x == null || !Number.isFinite(x)) return "—";
  return `${nf(x * 100, { minimumFractionDigits: dp, maximumFractionDigits: dp, signDisplay: "always" })}%`;
}

// premium in basis points — the perp/spot dislocation the bot scalps
export function bps(ratio, dp = 1) {
  if (ratio == null || !Number.isFinite(ratio)) return "—";
  return `${nf(ratio * 1e4, { minimumFractionDigits: dp, maximumFractionDigits: dp })} bp`;
}

export function usd(x, dp = 2) {
  if (x == null || !Number.isFinite(x)) return "—";
  return nf(x, { style: "currency", currency: "USD", minimumFractionDigits: dp, maximumFractionDigits: dp });
}

// compact 1.2M / 340K for OI + volume columns
export function compact(x) {
  if (x == null || !Number.isFinite(x)) return "—";
  return new Intl.NumberFormat(L, { notation: "compact", maximumFractionDigits: 1 }).format(x);
}

// price with sensible precision by magnitude
export function price(x) {
  if (x == null || !Number.isFinite(x)) return "—";
  const dp = x >= 1000 ? 1 : x >= 1 ? 2 : x >= 0.01 ? 4 : 6;
  return nf(x, { minimumFractionDigits: dp, maximumFractionDigits: dp });
}

// plain grouped number (locale-aware) — for sizes/quantities without a unit
export function num(x, dp = 0) {
  if (x == null || !Number.isFinite(x)) return "—";
  return nf(x, { minimumFractionDigits: dp, maximumFractionDigits: dp });
}

export function shortAddr(a) {
  if (!a) return "";
  return `${a.slice(0, 6)}…${a.slice(-4)}`;
}

export function isAddress(a) {
  return /^0x[a-fA-F0-9]{40}$/.test((a || "").trim());
}

export const sign = (x) => (x > 0 ? "pos" : x < 0 ? "neg" : "flat");
