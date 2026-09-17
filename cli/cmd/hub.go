package cmd

import (
	"context"
	"fmt"
	"strings"

	"github.com/RyanMoreau/dn/cli/internal/style"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
)

// hub is the home screen: run `dn` with no command and you land here — a menu
// of every action with its keybinding on-screen, so nothing has to be
// memorized. Live views (watch, feed) embed and run until Esc; the one-shot
// reports prompt for their input and render inline. Each menu entry reuses the
// exact renderX/newXModel the standalone commands use — one source of truth.

var hubCmd = &cobra.Command{
	Use:    "hub",
	Short:  "Interactive home screen — every command, menu-driven",
	Hidden: true, // also the default when `dn` is run bare
	RunE: func(cmd *cobra.Command, args []string) error {
		return runHub()
	},
}

func runHub() error {
	p := tea.NewProgram(newHubModel(), tea.WithAltScreen())
	_, err := p.Run()
	return err
}

type hubMode int

const (
	modeMenu hubMode = iota
	modeLive
	modePrompt
	modeLoading
	modeResult
)

type hubItem struct {
	key   string // shortcut letter
	label string
	desc  string
	kind  string // live-watch, live-feed, board, spread, size, positions, harvest
	// prompt is the input hint for kinds that take arguments (empty = no input).
	prompt string
}

type hubModel struct {
	mode          hubMode
	cursor        int
	items         []hubItem
	sub           tea.Model // active embedded live view
	active        hubItem   // item being prompted / run
	input         string    // prompt buffer
	result        string    // rendered one-shot output
	offset        int       // result scroll offset
	err           error
	width, height int
	frame         int
	spin          []string
}

type resultMsg struct {
	text string
	err  error
}

func newHubModel() hubModel {
	return hubModel{
		mode:   modeMenu,
		width:  100,
		height: 24,
		spin:   []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"},
		items: []hubItem{
			{key: "w", label: "Watch", desc: "live funding board, refreshing in place", kind: "live-watch"},
			{key: "f", label: "Feed", desc: "opportunity tape — carries open, flip, heat, fade", kind: "live-feed"},
			{key: "b", label: "Board", desc: "funding board snapshot, ranked by APR", kind: "board"},
			{key: "s", label: "Spread", desc: "one coin: funding, trend, carry setup", kind: "spread", prompt: "coin  (e.g. BTC)"},
			{key: "z", label: "Size", desc: "walk the book: can it absorb your size?", kind: "size", prompt: "coin usd [buy|sell]  (e.g. BTC 25000 buy)"},
			{key: "h", label: "Harvest", desc: "delta-neutral carry plan, dry-run", kind: "harvest", prompt: "coin usd  (e.g. SOL 50000)"},
			{key: "p", label: "Positions", desc: "any wallet's open book, read-only", kind: "positions", prompt: "address  (0x…)"},
			{key: "a", label: "Copilot", desc: "read a wallet and raise what's useful", kind: "copilot", prompt: "address  (0x…)  ·  or type: demo"},
		},
	}
}

func (m hubModel) Init() tea.Cmd { return spinTick() }

func (m hubModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// Window size is relevant in every mode; record it and forward to any live
	// submodel so its layout tracks the terminal.
	if ws, ok := msg.(tea.WindowSizeMsg); ok {
		m.width, m.height = ws.Width, ws.Height
		if m.mode == modeLive && m.sub != nil {
			m.sub, _ = m.sub.Update(msg)
		}
		return m, nil
	}

	switch m.mode {
	case modeLive:
		return m.updateLive(msg)
	case modePrompt:
		return m.updatePrompt(msg)
	case modeResult:
		return m.updateResult(msg)
	case modeLoading:
		return m.updateLoading(msg)
	default:
		return m.updateMenu(msg)
	}
}

func (m hubModel) updateMenu(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case spinMsg:
		m.frame = (m.frame + 1) % len(m.spin)
		return m, spinTick()
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c", "esc":
			return m, tea.Quit
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.items)-1 {
				m.cursor++
			}
		case "enter":
			return m.launch(m.items[m.cursor])
		default:
			// Jump straight to an item by its shortcut letter.
			for _, it := range m.items {
				if msg.String() == it.key {
					return m.launch(it)
				}
			}
		}
	}
	return m, nil
}

// launch enters the right mode for an item: embed a live view, prompt for
// input, or run a no-input report immediately.
func (m hubModel) launch(it hubItem) (tea.Model, tea.Cmd) {
	m.active = it
	m.err = nil
	switch it.kind {
	case "live-watch":
		m.sub = newWatchModel()
		m.mode = modeLive
		return m, m.sub.Init()
	case "live-feed":
		m.sub = newFeedModel()
		m.mode = modeLive
		return m, m.sub.Init()
	case "board":
		m.mode = modeLoading
		return m, runItem(it, "")
	default: // takes input
		m.input = ""
		m.mode = modePrompt
		return m, nil
	}
}

func (m hubModel) updateLive(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok {
		switch key.String() {
		case "esc", "q":
			// Leave the live view and stop its refresh loop by dropping it.
			m.sub = nil
			m.mode = modeMenu
			return m, nil
		case "ctrl+c":
			return m, tea.Quit
		}
	}
	if m.sub == nil {
		m.mode = modeMenu
		return m, nil
	}
	var cmd tea.Cmd
	m.sub, cmd = m.sub.Update(msg)
	return m, cmd
}

func (m hubModel) updatePrompt(msg tea.Msg) (tea.Model, tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		if _, isSpin := msg.(spinMsg); isSpin {
			m.frame = (m.frame + 1) % len(m.spin)
			return m, spinTick()
		}
		return m, nil
	}
	switch key.Type {
	case tea.KeyEsc:
		m.mode = modeMenu
		return m, nil
	case tea.KeyCtrlC:
		return m, tea.Quit
	case tea.KeyEnter:
		m.mode = modeLoading
		return m, runItem(m.active, m.input)
	case tea.KeyBackspace:
		if n := len(m.input); n > 0 {
			r := []rune(m.input)
			m.input = string(r[:len(r)-1])
		}
	case tea.KeySpace:
		m.input += " "
	case tea.KeyRunes:
		m.input += string(key.Runes)
	}
	return m, nil
}

func (m hubModel) updateLoading(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case spinMsg:
		m.frame = (m.frame + 1) % len(m.spin)
		return m, spinTick()
	case resultMsg:
		if msg.err != nil {
			m.err = msg.err
		} else {
			m.result = msg.text
			m.offset = 0
		}
		m.mode = modeResult
		return m, nil
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m hubModel) updateResult(msg tea.Msg) (tea.Model, tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	switch key.String() {
	case "esc", "q", "backspace", "enter":
		m.mode = modeMenu
		m.result = ""
		m.err = nil
	case "ctrl+c":
		return m, tea.Quit
	case "up", "k":
		if m.offset > 0 {
			m.offset--
		}
	case "down", "j":
		m.offset++
	}
	return m, nil
}

// runItem parses the prompt input for an item and calls the shared renderer.
func runItem(it hubItem, input string) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		f := strings.Fields(strings.TrimSpace(input))
		switch it.kind {
		case "board":
			s, err := renderBoard(ctx, 20, 0)
			return resultMsg{s, err}
		case "spread":
			if len(f) < 1 {
				return resultMsg{err: fmt.Errorf("enter a coin, e.g. BTC")}
			}
			s, err := renderSpread(ctx, strings.ToUpper(f[0]), 10000)
			return resultMsg{s, err}
		case "size":
			if len(f) < 2 {
				return resultMsg{err: fmt.Errorf("enter: coin usd [buy|sell], e.g. BTC 25000 buy")}
			}
			side := "buy"
			if len(f) >= 3 {
				side = f[2]
			}
			s, err := renderSize(ctx, strings.ToUpper(f[0]), f[1], side)
			return resultMsg{s, err}
		case "harvest":
			if len(f) < 2 {
				return resultMsg{err: fmt.Errorf("enter: coin usd, e.g. SOL 50000")}
			}
			s, err := renderHarvest(ctx, strings.ToUpper(f[0]), f[1], 0.00035, false)
			return resultMsg{s, err}
		case "positions":
			if len(f) < 1 {
				return resultMsg{err: fmt.Errorf("enter a wallet address (0x…)")}
			}
			s, err := renderPositions(ctx, f[0])
			return resultMsg{s, err}
		case "copilot":
			if len(f) < 1 {
				return resultMsg{err: fmt.Errorf("enter a wallet address (0x…) or type: demo")}
			}
			s, err := renderCopilot(ctx, f[0])
			return resultMsg{s, err}
		}
		return resultMsg{err: fmt.Errorf("unknown action")}
	}
}

func (m hubModel) View() string {
	switch m.mode {
	case modeLive:
		if m.sub != nil {
			return m.sub.View() + style.Dim.Render("  esc back to menu")
		}
		return ""
	case modePrompt:
		return m.viewPrompt()
	case modeLoading:
		return m.viewLoading()
	case modeResult:
		return m.viewResult()
	default:
		return m.viewMenu()
	}
}

func (m hubModel) viewMenu() string {
	var b strings.Builder
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, style.Banner("delta-neutral funding terminal · Hyperliquid"))
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, style.Eyebrow("WHAT DO YOU WANT TO DO"))
	fmt.Fprintln(&b)

	for i, it := range m.items {
		cursor := "  "
		key := style.Dim.Render("[" + it.key + "]")
		label := style.Cell.Render(fmt.Sprintf("%-10s", it.label))
		desc := style.Dim.Render(it.desc)
		if i == m.cursor {
			cursor = style.AcidS.Render("▸ ")
			key = style.AcidS.Render("[" + it.key + "]")
			label = style.AcidS.Bold(true).Render(fmt.Sprintf("%-10s", it.label))
			desc = style.Sub.Render(it.desc)
		}
		fmt.Fprintf(&b, "  %s%s %s  %s\n", cursor, key, label, desc)
	}

	fmt.Fprintln(&b)
	fmt.Fprintln(&b, style.Dim.Render("  ↑/↓ move · enter or [key] select · q quit · read-only · not financial advice"))
	return b.String()
}

func (m hubModel) viewPrompt() string {
	var b strings.Builder
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, style.Banner(m.active.label+" · "+m.active.desc))
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, style.Eyebrow("INPUT"))
	fmt.Fprintln(&b, "  "+style.Dim.Render(m.active.prompt))
	fmt.Fprintln(&b)
	caret := style.AcidS.Render("▏")
	fmt.Fprintf(&b, "  %s %s%s\n", style.Dim.Render("›"), style.Cell.Render(m.input), caret)
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, style.Dim.Render("  enter run · esc back"))
	return b.String()
}

func (m hubModel) viewLoading() string {
	return "\n" + style.Banner(m.active.label) + "\n\n  " +
		style.AcidS.Render(m.spin[m.frame]) + style.Dim.Render("  fetching from Hyperliquid…") + "\n"
}

func (m hubModel) viewResult() string {
	body := m.result
	if m.err != nil {
		body = "\n" + style.Bad.Render("  "+m.err.Error()) + "\n"
	}

	// Windowed scroll so long reports (a full board) don't overflow.
	lines := strings.Split(strings.TrimRight(body, "\n"), "\n")
	view := max(m.height-2, 5)
	if m.offset > len(lines)-view {
		m.offset = max(len(lines)-view, 0)
	}
	if m.offset < 0 {
		m.offset = 0
	}
	end := min(m.offset+view, len(lines))
	shown := strings.Join(lines[m.offset:end], "\n")

	more := ""
	if len(lines) > view {
		more = style.Dim.Render(fmt.Sprintf("  ↑/↓ scroll · %d-%d of %d lines · ", m.offset+1, end, len(lines)))
	}
	return shown + "\n" + more + style.Dim.Render("esc back to menu")
}

func init() {
	rootCmd.AddCommand(hubCmd)
	// Bare `dn` (no subcommand) launches the hub instead of printing help.
	rootCmd.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) > 0 {
			return cmd.Help()
		}
		return runHub()
	}
}
