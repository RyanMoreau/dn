package cmd

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/RyanMoreau/dn/cli/internal/basis"
	"github.com/RyanMoreau/dn/cli/internal/style"
	"github.com/RyanMoreau/dn/cli/internal/venue"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
)

// feed is a live opportunity tape. Where `watch` repaints a ranked table in
// place, `feed` prints one scrolling line per *event*: a market clears the
// carry screen (OPEN), its funding sign flips the profitable side (FLIP), the
// rate jumps (HEAT), or it drops back below the bar (FADE). Funding on HL moves
// hourly, so the first scan prints the whole current opportunity set and later
// scans print the churn as rates drift around the threshold.

var (
	feedMinAPR   float64
	feedMinVol   float64
	feedInterval int
	feedFee      float64
	feedHeat     float64
)

var feedCmd = &cobra.Command{
	Use:   "feed",
	Short: "Live opportunity tape — carry entries as they open, flip, heat, and fade",
	Long: style.Banner("opportunity tape · Hyperliquid") + "\n\n" +
		"A scrolling feed of delta-neutral carry entry signals. Each line is an\n" +
		"event: a market clearing the funding screen, flipping side, heating up, or\n" +
		"fading. Read-only, places nothing. Not financial advice.",
	RunE: func(cmd *cobra.Command, args []string) error {
		m := newFeedModel()
		m.minAPR = feedMinAPR
		m.minVol = feedMinVol
		m.fee = feedFee
		m.heat = feedHeat
		m.interval = time.Duration(feedInterval) * time.Second
		p := tea.NewProgram(m, tea.WithAltScreen())
		_, err := p.Run()
		return err
	},
}

// newFeedModel builds a feed model with sensible defaults, shared by the `feed`
// command and the hub TUI.
func newFeedModel() feedModel {
	return feedModel{
		hl:       venue.NewHyperliquid(),
		minAPR:   10,
		minVol:   1_000_000,
		fee:      0.00035,
		heat:     5,
		interval: 10 * time.Second,
		live:     map[string]marketState{},
		height:   24,
		width:    100,
		spin:     []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"},
	}
}

type scanMsg struct {
	cands []venue.Market
	err   error
}

type marketState struct {
	apr  float64
	side string
}

type feedEvent struct {
	t    time.Time
	kind string // OPEN, FLIP, HEAT, FADE
	coin string
	side string // perp side to take
	apr  float64
	px   float64
	vol  float64
	be   float64 // break-even hours
}

type feedModel struct {
	hl               *venue.Hyperliquid
	minAPR, minVol   float64
	fee, heat        float64
	interval         time.Duration
	live             map[string]marketState
	events           []feedEvent
	scanned, emitted int
	scans            int
	lastScan         time.Time
	err              error
	loading          bool
	width, height    int
	frame            int
	spin             []string
}

func (m feedModel) scan() tea.Cmd {
	hl, minAPR, minVol := m.hl, m.minAPR, m.minVol
	return func() tea.Msg {
		ms, err := hl.Markets(context.Background())
		if err != nil {
			return scanMsg{err: err}
		}
		cands := ms[:0:0]
		for _, mk := range ms {
			if math.Abs(mk.FundingAPR()) >= minAPR && mk.DayVolume >= minVol {
				cands = append(cands, mk)
			}
		}
		slices.SortFunc(cands, func(a, b venue.Market) int {
			return cmp.Compare(math.Abs(b.FundingAPR()), math.Abs(a.FundingAPR()))
		})
		return scanMsg{cands: cands}
	}
}

func (m feedModel) Init() tea.Cmd {
	return tea.Batch(m.scan(), spinTick())
}

func (m feedModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c", "esc":
			return m, tea.Quit
		case "c":
			m.events = nil
		case "r":
			m.loading = true
			return m, m.scan()
		}
	case scanMsg:
		m.loading = false
		if msg.err != nil {
			m.err = msg.err
			return m, tick(m.interval)
		}
		m.err = nil
		m.diff(msg.cands)
		m.scanned = len(msg.cands)
		m.scans++
		m.lastScan = time.Now()
		return m, tick(m.interval)
	case tickMsg:
		m.loading = true
		return m, m.scan()
	case spinMsg:
		m.frame = (m.frame + 1) % len(m.spin)
		return m, spinTick()
	}
	return m, nil
}

// diff turns the new candidate set into events against the live set.
func (m *feedModel) diff(cands []venue.Market) {
	now := time.Now()
	next := make(map[string]marketState, len(cands))
	seen := map[string]bool{}
	first := m.scans == 0

	for _, mk := range cands {
		apr := mk.FundingAPR()
		perp, _ := basis.HarvestSide(mk.FundingHourly)
		seen[mk.Coin] = true
		ev := feedEvent{
			t: now, coin: mk.Coin, side: perp, apr: apr,
			px: mk.Mark, vol: mk.DayVolume,
			be: basis.BreakevenHours(mk.FundingHourly, m.fee),
		}
		prev, was := m.live[mk.Coin]
		switch {
		case !was:
			ev.kind = "OPEN"
			m.push(ev)
		case prev.side != perp:
			ev.kind = "FLIP"
			m.push(ev)
		case math.Abs(apr)-math.Abs(prev.apr) >= m.heat && !first:
			ev.kind = "HEAT"
			m.push(ev)
		}
		next[mk.Coin] = marketState{apr: apr, side: perp}
	}

	// Anything live last scan but absent now has faded below the screen.
	for coin, st := range m.live {
		if !seen[coin] {
			m.push(feedEvent{t: now, kind: "FADE", coin: coin, side: st.side, apr: st.apr})
		}
	}
	m.live = next
}

func (m *feedModel) push(ev feedEvent) {
	m.events = append(m.events, ev)
	m.emitted++
	if len(m.events) > 1000 { // rolling buffer
		m.events = m.events[len(m.events)-1000:]
	}
}

func (m feedModel) View() string {
	head := style.Banner("opportunity tape · Hyperliquid")

	spin := "  "
	if m.loading {
		spin = style.AcidS.Render(m.spin[m.frame] + " ")
	}
	status := style.Dim.Render("scanning…")
	if !m.lastScan.IsZero() {
		status = style.Dim.Render(fmt.Sprintf(
			"live %d · events %d · scan #%d %s · every %ds",
			m.scanned, m.emitted, m.scans, m.lastScan.Format("15:04:05"), int(m.interval.Seconds()),
		))
	}
	screen := style.Dim.Render(fmt.Sprintf(
		"screen: |funding| ≥ %s/yr · 24h vol ≥ $%s",
		style.Pct(m.minAPR, 0), style.Compact(m.minVol),
	))

	if m.err != nil {
		return "\n" + head + "\n\n" + style.Bad.Render("  "+m.err.Error()) + "\n\n" +
			style.Dim.Render("  r retry · q quit") + "\n"
	}

	// Show the last N events, oldest first so the newest prints at the bottom
	// and the tape scrolls upward.
	body := "  " + style.Dim.Render("waiting for first scan…")
	if len(m.events) > 0 {
		visible := max(m.height-7, 3)
		evs := m.events
		if len(evs) > visible {
			evs = evs[len(evs)-visible:]
		}
		lines := make([]string, len(evs))
		for i, ev := range evs {
			lines[i] = m.line(ev)
		}
		body = strings.Join(lines, "\n")
	}

	foot := style.Dim.Render("  r scan now · c clear · q quit · positive funding pays shorts · not financial advice")
	return "\n" + head + "\n  " + spin + status + "\n  " + screen + "\n\n" + body + "\n\n" + foot + "\n"
}

func (m feedModel) line(ev feedEvent) string {
	ts := style.Dim.Render(ev.t.Format("15:04:05"))

	var tag string
	switch ev.kind {
	case "OPEN":
		tag = style.GoodPill.Render("OPEN")
	case "FLIP":
		tag = style.Pill.Render("FLIP")
	case "HEAT":
		tag = style.WheatS.Bold(true).Render("↑HEAT")
	case "FADE":
		tag = style.Dim.Render(" fade")
	}

	coin := style.Cell.Bold(true).Render(fmt.Sprintf("%-7s", ev.coin))
	if ev.kind == "FADE" {
		return fmt.Sprintf("  %s  %-6s  %s  %s", ts, tag, coin,
			style.Dim.Render("dropped below screen"))
	}

	side := style.Good.Render("SHORT")
	if ev.side == "long" {
		side = style.Bad.Render(" LONG")
	}
	apr := style.SignedPct(ev.apr, 1)
	px := style.Dim.Render("@ " + style.Price(ev.px))
	vol := style.Dim.Render("vol $" + style.Compact(ev.vol))
	be := style.Dim.Render(fmt.Sprintf("be %s", breakeven(ev.be)))

	return fmt.Sprintf("  %s  %-6s  %s  %s  %s  %s  %s  %s",
		ts, tag, coin, side, fmt.Sprintf("%14s", apr), px, vol, be)
}

func breakeven(h float64) string {
	if math.IsInf(h, 1) {
		return "—"
	}
	if h < 1 {
		return fmt.Sprintf("%dm", int(math.Round(h*60)))
	}
	return fmt.Sprintf("%.1fh", h)
}

func init() {
	feedCmd.Flags().Float64Var(&feedMinAPR, "min-apr", 10, "minimum annualized funding to flag (percent)")
	feedCmd.Flags().Float64Var(&feedMinVol, "min-vol", 1_000_000, "minimum 24h USD volume to flag")
	feedCmd.Flags().IntVar(&feedInterval, "interval", 10, "seconds between scans")
	feedCmd.Flags().Float64Var(&feedFee, "fee", 0.00035, "taker fee per leg, for break-even (fraction)")
	feedCmd.Flags().Float64Var(&feedHeat, "heat", 5, "APR jump (pts) since last print to flag a HEAT event")
}
