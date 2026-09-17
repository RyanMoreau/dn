package cmd

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/RyanMoreau/dn/cli/internal/basis"
	"github.com/RyanMoreau/dn/cli/internal/copilot"
	"github.com/RyanMoreau/dn/cli/internal/style"
	"github.com/RyanMoreau/dn/cli/internal/venue"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"
)

// copilot is the read-only wallet analyst: hand it an address and it walks the
// account through the venue adapter — positions, the funding board, funding
// history, the book for idle cash — narrating each read as it goes, then raises
// what's useful in plain English (which legs collect, which pay, what flipped,
// what's near the wall, where idle cash could earn). It places nothing.
//
// The judgment is a pure, tested analyzer (internal/copilot) over real live data
// — not a model call. There is deliberately no LLM here: it runs offline and the
// same inputs always produce the same findings. Anyone who wants natural-language
// synthesis can pipe the structured output (e.g. from `dn mcp`) into a model they
// run themselves — a local Llama, whatever. That's their choice, not a dependency
// of this tool.

var (
	copilotDemo   bool
	copilotFee    float64
	copilotMinVol float64
)

var copilotCmd = &cobra.Command{
	Use:     "copilot <address>",
	Aliases: []string{"analyze"},
	Short:   "Read-only wallet analyst — narrates the account and raises what's useful",
	Long: style.Banner("wallet copilot · read-only") + "\n\n" +
		"Hand it a wallet and it reads the account, the funding board, and funding\n" +
		"history straight from Hyperliquid, then raises what's useful: which legs\n" +
		"collect funding, which pay, what just flipped, what's near liquidation, and\n" +
		"where idle cash could earn. Reads only public endpoints. Not financial advice.\n\n" +
		"  dn copilot 0x…            analyze a live wallet\n" +
		"  dn copilot --demo         play a canned wallet offline (for demos)",
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		var v venue.Venue = venue.NewHyperliquid()
		address := ""
		if len(args) > 0 {
			address = args[0]
		}
		if copilotDemo {
			v = copilot.DemoVenue{}
			address = copilot.DemoAddress()
		}
		if address == "" {
			return fmt.Errorf("give a wallet address (0x…) or use --demo")
		}
		p := tea.NewProgram(newCopilotModel(v, address, copilotDemo))
		_, err := p.Run()
		return err
	},
}

// cstep is one narrated read against the venue.
type cstep struct {
	label  string
	status int // stepRunning, stepOK, stepFail
	note   string
}

const (
	stepRunning = iota
	stepOK
	stepFail
)

type copilotModel struct {
	v       venue.Venue
	demo    bool
	address string

	steps []cstep

	acct        venue.Account
	marketBy    map[string]venue.Market
	hist        map[string][]venue.FundingPoint
	held        []string
	histIdx     int
	idleUSD     float64
	idleCoin    string
	idleFill    basis.Fill
	idleChecked bool

	findings []copilot.Finding
	done     bool
	err      error

	frame  int
	spin   []string
	offset int
	height int
}

func newCopilotModel(v venue.Venue, address string, demo bool) copilotModel {
	return copilotModel{
		v:        v,
		demo:     demo,
		address:  address,
		marketBy: map[string]venue.Market{},
		hist:     map[string][]venue.FundingPoint{},
		height:   30,
		spin:     []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"},
	}
}

// --- messages, one per read ---

type coAcctMsg struct {
	acct venue.Account
	err  error
}
type coBoardMsg struct {
	board []venue.Market
	err   error
}
type coHistMsg struct {
	coin string
	hist []venue.FundingPoint
	err  error
}
type coBookMsg struct {
	fill basis.Fill
	err  error
}
type coDoneMsg struct{ findings []copilot.Finding }

// pace adds a small, human-visible beat between reads in demo mode so the
// narration plays like a live agent instead of blinking through instantly.
func (m copilotModel) pace(cmd tea.Cmd) tea.Cmd {
	if !m.demo {
		return cmd
	}
	return tea.Sequence(tea.Tick(650*time.Millisecond, func(time.Time) tea.Msg { return nil }), cmd)
}

func (m copilotModel) Init() tea.Cmd {
	return tea.Batch(spinTick(), m.pace(m.fetchAcct()))
}

func (m copilotModel) fetchAcct() tea.Cmd {
	v, addr := m.v, m.address
	return func() tea.Msg {
		a, err := v.Account(context.Background(), addr)
		return coAcctMsg{a, err}
	}
}

func (m copilotModel) fetchBoard() tea.Cmd {
	v := m.v
	return func() tea.Msg {
		ms, err := v.Markets(context.Background())
		return coBoardMsg{ms, err}
	}
}

func (m copilotModel) fetchHist(coin string) tea.Cmd {
	v := m.v
	return func() tea.Msg {
		h, err := v.FundingHistory(context.Background(), coin, 0)
		return coHistMsg{coin, h, err}
	}
}

func (m copilotModel) fetchBook(coin string, side string, usd float64) tea.Cmd {
	v := m.v
	return func() tea.Msg {
		b, err := v.Book(context.Background(), coin)
		if err != nil {
			return coBookMsg{err: err}
		}
		return coBookMsg{fill: basis.Absorb(b, side, usd)}
	}
}

func (m copilotModel) analyze() tea.Cmd {
	in := copilot.Input{
		Account:  m.acct,
		Markets:  m.marketBy,
		History:  m.hist,
		Fee:      copilotFee,
		IdleUSD:  m.idleUSD,
		IdleCoin: m.idleCoin,
		IdleFill: m.idleFill,
	}
	return func() tea.Msg { return coDoneMsg{copilot.Analyze(in)} }
}

func (m copilotModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.height = msg.Height
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c", "esc":
			return m, tea.Quit
		case "up", "k":
			if m.offset > 0 {
				m.offset--
			}
		case "down", "j":
			m.offset++
		}
	case spinMsg:
		m.frame = (m.frame + 1) % len(m.spin)
		if !m.done {
			return m, spinTick()
		}
		return m, nil

	case coAcctMsg:
		if msg.err != nil {
			return m.fail(msg.err.Error())
		}
		m.acct = msg.acct
		m.completeLast(fmt.Sprintf("%d position(s) · value %s · %s idle",
			len(m.acct.Positions), style.USD(m.acct.Value, 0), style.USD(m.acct.Withdrawable, 0)))
		m.pushStep("pulling the funding board  " + dimCall("venue.Markets()"))
		return m, m.pace(m.fetchBoard())

	case coBoardMsg:
		if msg.err != nil {
			return m.fail(msg.err.Error())
		}
		for _, mk := range msg.board {
			m.marketBy[mk.Coin] = mk
		}
		m.completeLast(fmt.Sprintf("%d markets ranked by funding", len(msg.board)))

		// Which held coins have a live market? Those get a history read.
		seen := map[string]bool{}
		for _, p := range m.acct.Positions {
			if _, ok := m.marketBy[p.Coin]; ok && !seen[p.Coin] {
				m.held = append(m.held, p.Coin)
				seen[p.Coin] = true
			}
		}
		m.idleUSD = m.acct.Withdrawable
		if coin, _, ok := copilot.BestCarry(m.marketBy, copilotMinVol); ok {
			m.idleCoin = coin
		}
		return m, m.nextAfterBoard()

	case coHistMsg:
		if msg.err == nil {
			m.hist[msg.coin] = msg.hist
		}
		m.completeLast(histNote(msg.hist))
		m.histIdx++
		return m, m.nextAfterBoard()

	case coBookMsg:
		if msg.err == nil {
			m.idleFill = msg.fill
			m.completeLast(fmt.Sprintf("fills ~%.0f bps over %d level(s)", msg.fill.SlippageBps, msg.fill.Levels))
		} else {
			m.completeLast("book unavailable")
		}
		return m, m.nextAfterBoard()

	case coDoneMsg:
		m.completeLast(fmt.Sprintf("%d finding(s)", len(msg.findings)))
		m.findings = msg.findings
		m.done = true
		return m, nil
	}
	return m, nil
}

// nextAfterBoard drives the middle of the pipeline: read each held coin's
// funding history in turn, then walk the book for idle cash, then analyze.
func (m *copilotModel) nextAfterBoard() tea.Cmd {
	if m.histIdx < len(m.held) {
		coin := m.held[m.histIdx]
		m.pushStep("reading " + coin + " funding history  " + dimCall("venue.FundingHistory("+coin+")"))
		return m.pace(m.fetchHist(coin))
	}
	if !m.idleChecked {
		m.idleChecked = true
		if m.idleCoin != "" && m.idleUSD >= copilot.IdleFloor {
			side := "buy"
			if ps, _ := basis.HarvestSide(m.marketBy[m.idleCoin].FundingHourly); ps == "short" {
				side = "sell"
			}
			m.pushStep(fmt.Sprintf("walking %s book for %s idle  %s",
				m.idleCoin, style.USD(m.idleUSD, 0), dimCall("basis.Absorb()")))
			return m.pace(m.fetchBook(m.idleCoin, side, m.idleUSD))
		}
	}
	m.pushStep("thinking it through  " + dimCall("copilot.Analyze()"))
	return m.pace(m.analyze())
}

func histNote(h []venue.FundingPoint) string {
	if len(h) == 0 {
		return "no history"
	}
	w := basis.FundingWindows(h)
	return fmt.Sprintf("24h avg %s APR", style.SignedPct(w.H24, 1))
}

func dimCall(s string) string { return style.Dim.Render(s) }

func (m copilotModel) fail(msg string) (tea.Model, tea.Cmd) {
	if n := len(m.steps); n > 0 && m.steps[n-1].status == stepRunning {
		m.steps[n-1].status = stepFail
		m.steps[n-1].note = msg
	}
	m.err = fmt.Errorf("%s", msg)
	m.done = true
	return m, nil
}

func (m *copilotModel) pushStep(label string) {
	m.steps = append(m.steps, cstep{label: label, status: stepRunning})
}

func (m *copilotModel) completeLast(note string) {
	if n := len(m.steps); n > 0 {
		m.steps[n-1].status = stepOK
		m.steps[n-1].note = note
	}
}

func (m copilotModel) View() string {
	var b strings.Builder
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, style.Banner("wallet copilot · read-only"))
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, style.KV("Wallet", style.Cell.Render(shortAddr(m.address))))
	if m.demo {
		fmt.Fprintln(&b, style.KV("Mode", style.WheatS.Render("demo · canned wallet, offline")))
	}
	fmt.Fprintln(&b)

	for _, s := range m.steps {
		var icon string
		switch s.status {
		case stepOK:
			icon = style.Good.Render("✓")
		case stepFail:
			icon = style.Bad.Render("✗")
		default:
			icon = style.AcidS.Render(m.spin[m.frame])
		}
		line := fmt.Sprintf("  %s  %s", icon, s.label)
		if s.note != "" {
			line += style.Dim.Render("  — " + s.note)
		}
		fmt.Fprintln(&b, line)
	}

	if m.done && m.err == nil {
		fmt.Fprintln(&b)
		fmt.Fprintln(&b, style.Eyebrow("WHAT I'D RAISE"))
		fmt.Fprintln(&b)
		fmt.Fprint(&b, formatFindings(m.findings))
	}
	if m.err != nil {
		fmt.Fprintln(&b)
		fmt.Fprintln(&b, style.Bad.Render("  "+m.err.Error()))
	}

	fmt.Fprintln(&b)
	fmt.Fprintln(&b, style.Dim.Render("  read-only · reads only public endpoints · not financial advice · q quit"))

	// Windowed scroll so a busy wallet's findings never overflow the screen.
	lines := strings.Split(strings.TrimRight(b.String(), "\n"), "\n")
	view := max(m.height-1, 8)
	if len(lines) <= view {
		return b.String()
	}
	off := max(min(m.offset, len(lines)-view), 0)
	shown := strings.Join(lines[off:off+view], "\n")
	return shown + "\n" + style.Dim.Render(fmt.Sprintf("  ↑/↓ scroll · %d-%d of %d", off+1, off+view, len(lines)))
}

// findingTag maps a finding kind to its colored tag pill.
func findingTag(k copilot.Kind) string {
	switch k {
	case copilot.Alert:
		return style.BadPill.Render(" " + k.Tag() + " ")
	case copilot.Warn:
		return style.WheatS.Bold(true).Render("[" + k.Tag() + "]")
	case copilot.Idea:
		return style.Pill.Render(" " + k.Tag() + " ")
	case copilot.Good:
		return style.GoodPill.Render(" " + k.Tag() + " ")
	default:
		return style.Dim.Render("[" + k.Tag() + "]")
	}
}

// formatFindings renders findings as a block, shared by the TUI and the hub's
// static one-shot view.
func formatFindings(fs []copilot.Finding) string {
	if len(fs) == 0 {
		return style.Dim.Render("  Nothing to raise — no open positions and no idle cash to put to work.") + "\n"
	}
	var b strings.Builder
	wrap := lipgloss.NewStyle().Width(76)
	for _, f := range fs {
		fmt.Fprintf(&b, "  %s  %s\n", findingTag(f.Kind), style.Cell.Bold(true).Render(f.Title))
		detail := wrap.Render(f.Detail)
		for ln := range strings.SplitSeq(detail, "\n") {
			fmt.Fprintln(&b, "        "+style.Sub.Render(ln))
		}
		fmt.Fprintln(&b)
	}
	return b.String()
}

// renderCopilot is the hub's one-shot version: gather everything, then print the
// reads (already complete) and the findings. Same analyzer, same formatter — no
// streaming. Pass "demo" for the canned offline wallet.
func renderCopilot(ctx context.Context, address string) (string, error) {
	var v venue.Venue = venue.NewHyperliquid()
	if strings.EqualFold(address, "demo") {
		v = copilot.DemoVenue{}
		address = copilot.DemoAddress()
	}

	acct, err := v.Account(ctx, address)
	if err != nil {
		return "", err
	}
	board, err := v.Markets(ctx)
	if err != nil {
		return "", err
	}
	marketBy := make(map[string]venue.Market, len(board))
	for _, mk := range board {
		marketBy[mk.Coin] = mk
	}

	hist := map[string][]venue.FundingPoint{}
	seen := map[string]bool{}
	for _, p := range acct.Positions {
		if _, ok := marketBy[p.Coin]; !ok || seen[p.Coin] {
			continue
		}
		seen[p.Coin] = true
		if h, e := v.FundingHistory(ctx, p.Coin, 0); e == nil {
			hist[p.Coin] = h
		}
	}

	in := copilot.Input{Account: acct, Markets: marketBy, History: hist, Fee: copilotFee, IdleUSD: acct.Withdrawable}
	if coin, m, ok := copilot.BestCarry(marketBy, copilotMinVol); ok && acct.Withdrawable >= copilot.IdleFloor {
		side := "buy"
		if ps, _ := basis.HarvestSide(m.FundingHourly); ps == "short" {
			side = "sell"
		}
		if bk, e := v.Book(ctx, coin); e == nil {
			in.IdleCoin = coin
			in.IdleFill = basis.Absorb(bk, side, acct.Withdrawable)
		}
	}

	var b strings.Builder
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, style.Banner("wallet copilot · read-only"))
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, style.KV("Wallet", style.Cell.Render(shortAddr(address))))
	fmt.Fprintln(&b, style.KV("Read", style.Dim.Render(fmt.Sprintf("account · %d markets · %d histories", len(board), len(hist)))))
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, style.Eyebrow("WHAT I'D RAISE"))
	fmt.Fprintln(&b)
	fmt.Fprint(&b, formatFindings(copilot.Analyze(in)))
	fmt.Fprintln(&b, style.Dim.Render("  read-only · not financial advice"))
	return b.String(), nil
}

func shortAddr(a string) string {
	if len(a) <= 12 {
		return a
	}
	return a[:6] + "…" + a[len(a)-4:]
}

func init() {
	copilotCmd.Flags().BoolVar(&copilotDemo, "demo", false, "play a canned wallet offline (no network, deterministic)")
	copilotCmd.Flags().Float64Var(&copilotFee, "fee", 0.00035, "taker fee per leg, for break-even")
	copilotCmd.Flags().Float64Var(&copilotMinVol, "min-vol", 1_000_000, "min 24h volume for the idle-cash carry pick")
	rootCmd.AddCommand(copilotCmd)
}
