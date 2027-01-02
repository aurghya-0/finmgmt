package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// ---------- chart primitives used by the Reports screen ----------

// heatCells are the two-cell glyphs for the daily-spending heatmap, from
// lowest to highest intensity.
var heatCells = []string{"░░", "▒▒", "▓▓", "██"}

// heatStyle returns the theme style for a heatmap level (1..4).
func heatStyle(level int) lipgloss.Style {
	switch level {
	case 1:
		return styleHeat1
	case 2:
		return styleHeat2
	case 3:
		return styleHeat3
	default:
		return styleHeat4
	}
}

// meter renders a horizontal bar exactly width cells wide: filled cells in
// fill, the rest as a muted track. Non-zero values get at least one filled
// cell.
func meter(value, max int64, width int, fill lipgloss.Style) string {
	if width <= 0 {
		return ""
	}
	filled := 0
	if value > 0 && max > 0 {
		filled = int(float64(width) * float64(value) / float64(max))
		if filled < 1 {
			filled = 1
		}
		if filled > width {
			filled = width
		}
	}
	if filled == width {
		return fill.Render(strings.Repeat("█", width))
	}
	return fill.Render(strings.Repeat("█", filled)) + styleTrack.Render(strings.Repeat("░", width-filled))
}

// eighthBlocks are the partial-height block runes for vertical bars, 1/8
// through 8/8 of a cell.
var eighthBlocks = []rune("▁▂▃▄▅▆▇█")

// vbarEighths scales value against max into eighths of a cell over height
// rows. Non-zero values keep at least one eighth so small entries stay visible.
func vbarEighths(value, max int64, height int) int {
	if value <= 0 || max <= 0 || height <= 0 {
		return 0
	}
	e := int(float64(value) / float64(max) * float64(height*8))
	if e < 1 {
		e = 1
	}
	if e > height*8 {
		e = height * 8
	}
	return e
}

// vbarCell renders one cell of a vertical bar at row (0 = top) out of height
// rows. The top filled cell uses a partial block for sub-cell precision.
func vbarCell(eighths, row, height int, st lipgloss.Style) string {
	remaining := eighths - (height-1-row)*8
	if remaining <= 0 {
		return " "
	}
	if remaining >= 8 {
		return st.Render("█")
	}
	return st.Render(string(eighthBlocks[remaining-1]))
}

// barSeries is one coloured series in a grouped vertical bar chart.
type barSeries struct {
	values []int64
	style  lipgloss.Style
}

// barsGroupWidth is the horizontal stride of one bar group: one cell per
// series plus a two-cell gap, never narrower than four cells so three-letter
// month labels stay separated.
func barsGroupWidth(seriesCount int) int {
	if w := seriesCount + 2; w > 4 {
		return w
	}
	return 4
}

// groupedBarsWidth returns the natural width of a groupedBars chart: groups
// of one bar per series plus a two-space gap, with the final group as wide as
// its bars or its label, whichever is wider.
func groupedBarsWidth(labels []string, seriesCount int) int {
	if len(labels) == 0 || seriesCount == 0 {
		return 0
	}
	gw := barsGroupWidth(seriesCount)
	tail := seriesCount
	for _, l := range labels {
		if w := lipgloss.Width(l); w > tail {
			tail = w
		}
	}
	if tail > gw {
		tail = gw
	}
	return (len(labels)-1)*gw + tail
}

// groupedBars renders a vertical grouped bar chart. Each group holds one
// single-cell bar per series followed by two spaces, with labels beneath the
// groups. It returns height bar rows plus one label row, all padded to
// groupedBarsWidth.
func groupedBars(labels []string, series []barSeries, height int) []string {
	groups := len(labels)
	if groups == 0 || len(series) == 0 || height < 1 {
		return nil
	}
	var maxV int64
	for _, s := range series {
		for _, v := range s.values {
			if v > maxV {
				maxV = v
			}
		}
	}
	gap := 2
	width := groupedBarsWidth(labels, len(series))
	lines := make([]string, 0, height+1)
	for row := 0; row < height; row++ {
		var b strings.Builder
		for gi := 0; gi < groups; gi++ {
			for _, s := range series {
				var v int64
				if gi < len(s.values) {
					v = s.values[gi]
				}
				b.WriteString(vbarCell(vbarEighths(v, maxV, height), row, height, s.style))
			}
			b.WriteString(strings.Repeat(" ", gap))
		}
		lines = append(lines, fitWidth(strings.TrimRight(b.String(), " "), width))
	}
	gw := barsGroupWidth(len(series))
	var lb strings.Builder
	for gi := 0; gi < groups; gi++ {
		label := ""
		if gi < len(labels) {
			label = labels[gi]
		}
		lb.WriteString(fitWidth(truncate(label, gw), gw))
	}
	lines = append(lines, fitWidth(strings.TrimRight(lb.String(), " "), width))
	return lines
}

// joinLeftRight places left at the start and right at the end of a width-cell
// line. When both cannot fit, left wins and is truncated.
func joinLeftRight(left, right string, width int) string {
	lw, rw := lipgloss.Width(left), lipgloss.Width(right)
	if width <= 0 {
		return left + " " + right
	}
	if lw+rw+1 > width {
		return fitWidth(left, width)
	}
	return left + strings.Repeat(" ", width-lw-rw) + right
}

// sideBySide joins two blocks of lines with a gap. Lines of the left block
// are padded to leftWidth so the right block stays aligned; shorter blocks are
// padded with blank lines.
func sideBySide(left, right []string, leftWidth, gap int) []string {
	n := max(len(left), len(right))
	out := make([]string, n)
	for i := 0; i < n; i++ {
		l, r := "", ""
		if i < len(left) {
			l = fitWidth(left[i], leftWidth)
		}
		if i < len(right) {
			r = right[i]
		}
		switch {
		case r == "":
			out[i] = strings.TrimRight(l, " ")
		case l == "":
			out[i] = strings.Repeat(" ", leftWidth) + strings.Repeat(" ", gap) + r
		default:
			out[i] = l + strings.Repeat(" ", gap) + r
		}
	}
	return out
}

// statLine renders a muted label and a styled value for a chart stat panel.
func statLine(label, value string, labelW int, st lipgloss.Style) string {
	return styleMuted.Render(pad(truncate(label, labelW), labelW)) + " " + st.Render(value)
}
