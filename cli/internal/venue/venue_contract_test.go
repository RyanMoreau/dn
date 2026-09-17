package venue

// Compile-time proof that the Venue contract fits every exchange — the whole
// thesis of the rewrite. If a new adapter ever drifts from the interface, the
// build fails here, not at some call site.
var (
	_ Venue = (*Hyperliquid)(nil)
	_ Venue = (*Binance)(nil)
	_ Venue = (*Bybit)(nil)
)
