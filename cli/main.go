// Command dn is a delta-neutral funding terminal and (dry-run) harvester for
// Hyperliquid — the revival of an old FTX/Binance funding-arb bot, rebuilt
// around a single venue adapter. Read-only by default; keys, when a live path
// is armed, come from the environment and are never hardcoded.
package main

import (
	"fmt"
	"os"

	"github.com/RyanMoreau/dn/cli/cmd"
)

func main() {
	if err := cmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "dn:", err)
		os.Exit(1)
	}
}
