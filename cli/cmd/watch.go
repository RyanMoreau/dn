package cmd

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/RyanMoreau/dn/cli/internal/style"
	"github.com/RyanMoreau/dn/cli/internal/venue"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/lipgloss/table"
	"github.com/spf13/cobra"
)

var (
	watchTop      int
	watchInterval int
)

var watchCmd = &cobra.Command{
	Use:   "watch",
	Short: "Live funding board — refreshes in place until you quit (q)",
	RunE: func(cmd *cobra.Command, args []string) error {
		m := newWatchModel()
		m.top = watchTop
		m.interval = time.Duration(watchInterval) * time.Second
		p := tea.NewProgram(m, tea.WithAltScreen())
		_, err := p.Run()
		return err
	},
}

// newWatchModel builds a watch model with sensible defaults, shared by the
// `watch` command and the hub TUI.
func newWatchModel() watchModel {
	return watchModel{
		hl:       venue.NewHyperliquid(),
		top:      20,
		interval: 15 * time.Second,
		spin:     []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"},
	}
}

type marketsMsg struct {
	rows []venue.Market
	err  error
}
type tickMsg time.Time

type watchModel struct {
	hl       *venue.Hyperliquid
	top      int
	interval time.Duration
	rows     []venue.Market
	err      error
	loading  bool
	updated  time.Time
	frame    int
	spin     []string
}

func (m watchModel) fetch() tea.Cmd {
	hl := m.hl
	return func() tea.Msg {
		ms, err := hl.Markets(context.Background())
		if err != nil {
			return marketsMsg{err: err}
		}
		slices.SortFunc(ms, func(a, b venue.Market) int { return cmp.Compare(b.FundingAPR(), a.FundingAPR()) })
		return marketsMsg{rows: ms}
	}
}

func tick(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func spinTick() tea.Cmd {
	return tea.Tick(90*time.Millisecond, func(t time.Time) tea.Msg { return spinMsg{} })
}

type spinMsg struct{}

func (m watchModel) Init() tea.Cmd {
	m.loading = true
	return tea.Batch(m.fetch(), spinTick())
}

func (m watchModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c", "esc":
			return m, tea.Quit
		case "r":
			m.loading = true
			return m, m.fetch()
		}
	case marketsMsg:
		m.loading = false
		if msg.err != nil {
			m.err = msg.err
		} else {
			m.err = nil
			m.rows = msg.rows
			m.updated = time.Now()
		}
		return m, tick(m.interval)
	case tickMsg:
		m.loading = true
		return m, m.fetch()
	case spinMsg:
		m.frame = (m.frame + 1) % len(m.spin)
		return m, spinTick()
	}
	return m, nil
}

func (m watchModel) View() string {
	head := style.Banner("live funding · Hyperliquid")
	status := style.Dim.Render("  waiting for data…")
	if !m.updated.IsZero() {
		status = style.Dim.Render(fmt.Sprintf("  updated %s · refresh %ds", m.updated.Format("15:04:05"), int(m.interval.Seconds())))
	}
	if m.loading {
		status = style.AcidS.Render("  "+m.spin[m.frame]) + status
	}
	if m.err != nil {
		return "\n" + head + "\n\n" + style.Bad.Render("  "+m.err.Error()) + "\n\n" + style.Dim.Render("  r retry · q quit") + "\n"
	}

	rows := m.rows
	if m.top > 0 && len(rows) > m.top {
		rows = rows[:m.top]
	}

	t := table.New().
		Border(lipgloss.NormalBorder()).
		BorderStyle(lipgloss.NewStyle().Foreground(style.Line)).
		BorderRow(false).
		StyleFunc(func(row, col int) lipgloss.Style {
			s := lipgloss.NewStyle().Padding(0, 1)
			if row == table.HeaderRow {
				s = style.Header.Padding(0, 1)
			}
			if col > 0 {
				s = s.Align(lipgloss.Right)
			}
			return s
		}).
		Headers("MARKET", "PRICE", "FUNDING/YR", "PAYS", "24H VOL")

	for _, mk := range rows {
		pays := style.Good.Render("shorts")
		if mk.FundingHourly < 0 {
			pays = style.Bad.Render("longs")
		}
		t.Row(
			style.Cell.Render(mk.Coin),
			style.Price(mk.Mark),
			style.SignedPct(mk.FundingAPR(), 1),
			pays,
			"$"+style.Compact(mk.DayVolume),
		)
	}

	return "\n" + head + "\n" + status + "\n" + t.String() + "\n" +
		style.Dim.Render("  r refresh now · q quit · positive funding pays shorts · not financial advice") + "\n"
}

func init() {
	watchCmd.Flags().IntVar(&watchTop, "top", 20, "rows to show")
	watchCmd.Flags().IntVar(&watchInterval, "interval", 15, "seconds between refreshes")
}
