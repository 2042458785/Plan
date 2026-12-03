package tui

import (
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/shopspring/decimal"
)

// Bloomberg-grade ultra-clean, zero-noise color palette on pure black #000000.
var (
	styleScreen  = lipgloss.NewStyle().Background(lipgloss.Color("#000000"))
	styleText    = lipgloss.NewStyle().Foreground(lipgloss.Color("#CCCCCC"))
	styleDim     = lipgloss.NewStyle().Foreground(lipgloss.Color("#666666"))
	styleTitle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFFFF")).Bold(true)
	styleAccent  = lipgloss.NewStyle().Foreground(lipgloss.Color("#00D7FF")).Bold(true)
	styleBorder  = lipgloss.NewStyle().Foreground(lipgloss.Color("#333333"))
	styleFocus   = lipgloss.NewStyle().Foreground(lipgloss.Color("#00D7FF"))
	styleGreen   = lipgloss.NewStyle().Foreground(lipgloss.Color("#00FF00"))
	styleRed     = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF0000"))
	styleYellow  = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFF00"))
	styleBarBuy  = lipgloss.NewStyle().Foreground(lipgloss.Color("#00AA00"))
	styleBarSell = lipgloss.NewStyle().Foreground(lipgloss.Color("#AA0000"))
)

func sanitize(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

func trunc(s string, width int) string {
	if width <= 0 {
		return ""
	}
	return ansi.Truncate(sanitize(s), width, "")
}

func padLeft(s string, width int) string {
	s = trunc(s, width)
	w := ansi.StringWidth(s)
	if w >= width {
		return s
	}
	return strings.Repeat(" ", width-w) + s
}

func padRight(s string, width int) string {
	s = trunc(s, width)
	w := ansi.StringWidth(s)
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}

func fillStyled(s string, width int) string {
	if width <= 0 {
		return ""
	}
	s = ansi.Truncate(s, width, "")
	w := ansi.StringWidth(s)
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}

// drawBox draws a razor-thin Bloomberg pane using strictly ─ │ ┌ ┐ └ ┘.
func drawBox(title string, rows []string, width, height int, focused bool) []string {
	if width < 4 || height < 2 {
		return make([]string, max(0, height))
	}
	bStyle := styleBorder
	tStyle := styleTitle
	if focused {
		bStyle = styleFocus
		tStyle = styleAccent
		title = "> " + title
	}
	heading := " " + trunc(title, width-5) + " "
	rem := max(0, width-3-ansi.StringWidth(heading))
	top := bStyle.Render("┌─") + tStyle.Render(heading) + bStyle.Render(strings.Repeat("─", rem)+"┐")
	edge := bStyle.Render("│")
	lines := make([]string, 0, height)
	lines = append(lines, top)
	for i := 0; i < height-2; i++ {
		var row string
		if i < len(rows) {
			row = rows[i]
		}
		lines = append(lines, edge+fillStyled(row, width-2)+edge)
	}
	lines = append(lines, bStyle.Render("└"+strings.Repeat("─", width-2)+"┘"))
	return lines
}

func joinHorizontal(panes ...[]string) []string {
	if len(panes) == 0 || len(panes[0]) == 0 {
		return nil
	}
	h := len(panes[0])
	out := make([]string, h)
	for i := 0; i < h; i++ {
		parts := make([]string, len(panes))
		for j, p := range panes {
			if i < len(p) {
				parts[j] = p[i]
			}
		}
		out[i] = strings.Join(parts, " ")
	}
	return out
}

func fmtMoney(d decimal.Decimal) string {
	return d.StringFixed(2)
}

func fmtSignedMoney(d decimal.Decimal, places int32) string {
	txt := "$" + d.Abs().StringFixed(places)
	switch {
	case d.IsPositive():
		return styleGreen.Render("+" + txt)
	case d.IsNegative():
		return styleRed.Render("-" + txt)
	default:
		return styleText.Render("$0." + strings.Repeat("0", int(places)))
	}
}

func fmtSignedBps(d decimal.Decimal, width int) string {
	s := d.StringFixed(1)
	if d.IsPositive() {
		s = "+" + s
		return styleGreen.Render(padLeft(s, width))
	}
	if d.IsNegative() {
		if d.GreaterThanOrEqual(decimal.NewFromInt(-50)) {
			return styleYellow.Render(padLeft(s, width))
		}
		return styleDim.Render(padLeft(s, width))
	}
	return styleText.Render(padLeft(s, width))
}

func depthBar(size, maxSize decimal.Decimal, width int, buy bool) string {
	if width <= 0 {
		return ""
	}
	filled := 0
	if maxSize.IsPositive() && size.IsPositive() {
		ratio := size.Div(maxSize)
		f, _ := ratio.Mul(decimal.NewFromInt(int64(width))).Float64()
		filled = max(1, min(width, int(f+0.5)))
	}
	st := styleBarSell
	if buy {
		st = styleBarBuy
	}
	return st.Render(strings.Repeat("█", filled)) + styleDim.Render(strings.Repeat("░", width-filled))
}
