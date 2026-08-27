// Package style is the terminal look — the same acid-green terminal aesthetic
// as the web, via Charm's Lipgloss.
package style

import (
	"fmt"
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Palette (matches the web app).
var (
	Acid  = lipgloss.Color("#c9f75d")
	Pos   = lipgloss.Color("#4ade80")
	Neg   = lipgloss.Color("#ff5470")
	Ink   = lipgloss.Color("#e8edf2")
	Muted = lipgloss.Color("#6b7580")
	Faint = lipgloss.Color("#444c55")
	Line  = lipgloss.Color("#23282f")
	Wheat = lipgloss.Color("#e3c05a")
	Soil  = lipgloss.Color("#0d1014")
)

// Styles.
var (
	Title  = lipgloss.NewStyle().Foreground(Acid).Bold(true)
	Sub    = lipgloss.NewStyle().Foreground(Muted)
	Header = lipgloss.NewStyle().Foreground(Muted).Bold(true)
	Cell   = lipgloss.NewStyle().Foreground(Ink)
	Dim    = lipgloss.NewStyle().Foreground(Faint)
	Good   = lipgloss.NewStyle().Foreground(Pos)
	Bad    = lipgloss.NewStyle().Foreground(Neg)
	AcidS  = lipgloss.NewStyle().Foreground(Acid)
	WheatS = lipgloss.NewStyle().Foreground(Wheat)
	Pill   = lipgloss.NewStyle().Foreground(Soil).Background(Acid).Bold(true).Padding(0, 1)
	BadPill  = lipgloss.NewStyle().Foreground(lipgloss.Color("#06120a")).Background(Neg).Bold(true).Padding(0, 1)
	GoodPill = lipgloss.NewStyle().Foreground(lipgloss.Color("#06120a")).Background(Pos).Bold(true).Padding(0, 1)
	Box    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(Line).Padding(0, 1)
)

// Banner is the MONN·BOT wordmark line.
func Banner(tagline string) string {
	wm := lipgloss.NewStyle().Foreground(Ink).Bold(true).Render("MONN") +
		AcidS.Render("·") +
		lipgloss.NewStyle().Foreground(Ink).Bold(true).Render("BOT")
	return wm + "  " + Sub.Render(tagline)
}

// Sign renders text colored by the sign of x (green +, red -, dim 0).
func Sign(x float64, text string) string {
	switch {
	case x > 0:
		return Good.Render(text)
	case x < 0:
		return Bad.Render(text)
	default:
		return Dim.Render(text)
	}
}

// --- formatters (mirror the web) ---

// SignedPct: "+10.9%" / "-4.2%", colored by sign.
func SignedPct(x float64, dp int) string {
	sign := "+"
	if x < 0 {
		sign = "-"
	}
	return Sign(x, fmt.Sprintf("%s%.*f%%", sign, dp, math.Abs(x)))
}

// Pct plain (uncolored).
func Pct(x float64, dp int) string { return fmt.Sprintf("%.*f%%", dp, x) }

// Price with sensible precision by magnitude.
func Price(x float64) string {
	dp := 2
	switch {
	case x >= 1000:
		dp = 1
	case x >= 1:
		dp = 2
	case x >= 0.01:
		dp = 4
	default:
		dp = 6
	}
	return commas(x, dp)
}

// USD with commas + $ prefix.
func USD(x float64, dp int) string { return "$" + commas(x, dp) }

// Compact: $2.9B / 340K / 1.2M style magnitudes.
func Compact(x float64) string {
	neg := ""
	if x < 0 {
		neg = "-"
		x = -x
	}
	switch {
	case x >= 1e9:
		return neg + trim(x/1e9) + "B"
	case x >= 1e6:
		return neg + trim(x/1e6) + "M"
	case x >= 1e3:
		return neg + trim(x/1e3) + "K"
	default:
		return neg + trim(x)
	}
}

func trim(x float64) string {
	s := fmt.Sprintf("%.1f", x)
	s = strings.TrimSuffix(s, ".0")
	return s
}

// commas inserts thousands separators.
func commas(x float64, dp int) string {
	neg := x < 0
	s := fmt.Sprintf("%.*f", dp, math.Abs(x))
	intPart := s
	frac := ""
	if i := strings.IndexByte(s, '.'); i >= 0 {
		intPart, frac = s[:i], s[i:]
	}
	var out strings.Builder
	n := len(intPart)
	for i, c := range intPart {
		if i > 0 && (n-i)%3 == 0 {
			out.WriteByte(',')
		}
		out.WriteRune(c)
	}
	res := out.String() + frac
	if neg {
		return "-" + res
	}
	return res
}

// KV renders an aligned "key   value" row for detail views.
func KV(key, val string) string {
	k := lipgloss.NewStyle().Foreground(Muted).Width(18).Render(key)
	return "  " + k + "  " + val
}

// Eyebrow renders a small uppercase section label.
func Eyebrow(s string) string {
	return lipgloss.NewStyle().Foreground(Muted).Bold(true).Render("── " + s + " ──")
}

// Bar renders a small proportion bar (0..1) in a color.
func Bar(frac float64, width int, color lipgloss.Color) string {
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	fill := int(math.Round(frac * float64(width)))
	on := lipgloss.NewStyle().Foreground(color).Render(strings.Repeat("█", fill))
	off := Dim.Render(strings.Repeat("░", width-fill))
	return on + off
}
