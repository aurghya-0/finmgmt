package server

import (
	"fmt"
	"html"
	"html/template"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/money"
)

// compactMoney formats cents as a short axis label such as $1.2k or $950.
func compactMoney(cents int64, sym string) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	formatScaled := func(v float64, suffix string) string {
		s := strconv.FormatFloat(v, 'f', 2, 64)
		s = strings.TrimRight(s, "0")
		s = strings.TrimRight(s, ".")
		return sign + sym + s + suffix
	}
	switch {
	case cents >= 100_000_000:
		return formatScaled(float64(cents)/100_000_000, "m")
	case cents >= 100_000:
		return formatScaled(float64(cents)/100_000, "k")
	default:
		return fmt.Sprintf("%s%s%.0f", sign, sym, float64(cents)/100)
	}
}

// niceAxis rounds a value range outward to clean tick intervals.
func niceAxis(minV, maxV int64, targetIntervals int) (lo, hi, step int64) {
	if targetIntervals < 1 {
		targetIntervals = 3
	}
	if minV == maxV {
		return minV, maxV + 1, 1
	}
	raw := float64(maxV-minV) / float64(targetIntervals)
	mag := math.Pow(10, math.Floor(math.Log10(raw)))
	norm := raw / mag
	nice := 10.0
	switch {
	case norm <= 1:
		nice = 1
	case norm <= 2:
		nice = 2
	case norm <= 5:
		nice = 5
	}
	step = int64(math.Ceil(nice * mag))
	if step < 1 {
		step = 1
	}
	lo = int64(math.Floor(float64(minV)/float64(step))) * step
	hi = int64(math.Ceil(float64(maxV)/float64(step))) * step
	if hi <= lo {
		hi = lo + step
	}
	return lo, hi, step
}

func shortMonthLabel(month string) string {
	if t, err := time.Parse("2006-01", month); err == nil {
		return t.Format("Jan")
	}
	return month
}

func netWorthRangeLabel(n int, monthLabel string) string {
	if monthLabel == "" {
		return fmt.Sprintf("%d months", n)
	}
	return fmt.Sprintf("%d months to %s", n, monthLabel)
}

func renderNetWorthChart(points []model.MonthPoint, sym string, monthLabel string) template.HTML {
	if len(points) == 0 {
		return template.HTML(`<p class="empty">No net worth history yet.</p>`)
	}
	const (
		w      = 560.0
		h      = 190.0
		left   = 54.0
		right  = 14.0
		top    = 16.0
		bottom = 28.0
	)
	plotW := w - left - right
	plotH := h - top - bottom
	baseY := top + plotH

	dataMin, dataMax := points[0].Worth, points[0].Worth
	for _, p := range points {
		if p.Worth < dataMin {
			dataMin = p.Worth
		}
		if p.Worth > dataMax {
			dataMax = p.Worth
		}
	}
	minV, maxV := dataMin, dataMax
	if minV == maxV {
		pad := int64(math.Abs(float64(maxV))) / 10
		if pad < 1000 {
			pad = 1000
		}
		minV -= pad
		maxV += pad
	} else {
		pad := int64(float64(maxV-minV) * 0.14)
		if pad < 100 {
			pad = 100
		}
		minV -= pad
		maxV += pad
		if dataMin >= 0 && minV < 0 {
			minV = 0
		}
	}
	lo, hi, step := niceAxis(minV, maxV, 3)
	span := float64(hi - lo)
	yFor := func(v int64) float64 {
		return top + plotH*(1-float64(v-lo)/span)
	}

	var b strings.Builder
	b.WriteString(`<svg class="chart" viewBox="0 0 560 190" role="img" aria-labelledby="nwChartTitle">`)
	fmt.Fprintf(&b, `<title id="nwChartTitle">Net worth over the last %d months</title>`, len(points))
	b.WriteString(`<defs><linearGradient id="nwFill" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="var(--accent)" stop-opacity=".24"/><stop offset="1" stop-color="var(--accent)" stop-opacity="0"/></linearGradient></defs>`)

	// Horizontal grid and y-axis labels.
	for val, n := hi, 0; val >= lo && n < 10; val, n = val-step, n+1 {
		y := yFor(val)
		b.WriteString(`<line class="chart-grid" `)
		fmt.Fprintf(&b, `x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f"/>`, left, y, w-right, y)
		b.WriteString(`<text class="chart-axis" `)
		fmt.Fprintf(&b, `x="%.1f" y="%.1f" text-anchor="end">%s</text>`, left-7, y+3.5, html.EscapeString(compactMoney(val, sym)))
	}

	n := len(points)
	xFor := func(i int) float64 {
		if n == 1 {
			return left + plotW/2
		}
		return left + plotW*float64(i)/float64(n-1)
	}
	var pts strings.Builder
	var linePoints []string
	for i, p := range points {
		x, y := xFor(i), yFor(p.Worth)
		linePoints = append(linePoints, fmt.Sprintf("%.1f,%.1f", x, y))
		if i == 0 {
			fmt.Fprintf(&pts, "M %.1f %.1f", x, baseY)
		}
		fmt.Fprintf(&pts, " L %.1f %.1f", x, y)
	}
	fmt.Fprintf(&pts, " L %.1f %.1f Z", xFor(n-1), baseY)
	fmt.Fprintf(&b, `<path class="chart-area" d="%s"/>`, pts.String())
	fmt.Fprintf(&b, `<polyline class="chart-line" points="%s"/>`, strings.Join(linePoints, " "))

	// Month labels (all for 12 months fit comfortably at this width).
	for i, p := range points {
		x := xFor(i)
		b.WriteString(`<text class="chart-axis" `)
		fmt.Fprintf(&b, `x="%.1f" y="%.1f" text-anchor="middle">%s</text>`, x, h-8, html.EscapeString(shortMonthLabel(p.Month)))
	}
	// Dots on the line; the latest point is emphasized.
	for i, p := range points {
		cls := "chart-dot"
		r := 2.5
		if i == n-1 {
			cls = "chart-dot chart-dot-last"
			r = 4
		}
		b.WriteString(`<circle class="` + cls + `" `)
		fmt.Fprintf(&b, `cx="%.1f" cy="%.1f" r="%.1f"><title>%s: %s</title></circle>`,
			xFor(i), yFor(p.Worth), r, html.EscapeString(p.Month), html.EscapeString(money.Format(p.Worth, sym)))
	}
	b.WriteString(`</svg>`)
	return template.HTML(b.String())
}

func renderCashFlowChart(months []model.MonthSummary, sym string) template.HTML {
	if len(months) == 0 {
		return template.HTML(`<p class="empty">No cash flow history yet.</p>`)
	}
	var maxV int64
	for _, m := range months {
		if m.Income > maxV {
			maxV = m.Income
		}
		if m.Expense > maxV {
			maxV = m.Expense
		}
	}
	if maxV == 0 {
		return template.HTML(`<p class="empty">No income or spending recorded in the last 6 months.</p>`)
	}
	const (
		w      = 560.0
		h      = 190.0
		left   = 54.0
		right  = 14.0
		top    = 16.0
		bottom = 28.0
	)
	plotW := w - left - right
	plotH := h - top - bottom
	baseY := top + plotH

	var b strings.Builder
	b.WriteString(`<svg class="chart" viewBox="0 0 560 190" role="img" aria-labelledby="cfChartTitle">`)
	fmt.Fprintf(&b, `<title id="cfChartTitle">Income and spending over the last %d months</title>`, len(months))
	slotW := plotW / float64(len(months))
	barW := math.Min(18, slotW*0.24)
	gap := 4.0
	lo, hi, step := niceAxis(0, maxV, 3)
	if lo < 0 {
		lo = 0
	}
	for i, m := range months {
		slotX := left + slotW*float64(i)
		groupW := barW*2 + gap
		startX := slotX + (slotW-groupW)/2
		label := shortMonthLabel(m.Month)
		b.WriteString(renderFlowBar(startX, baseY, barW, plotH, hi, m.Income, "chart-bar-in", label+" income", sym))
		b.WriteString(renderFlowBar(startX+barW+gap, baseY, barW, plotH, hi, m.Expense, "chart-bar-out", label+" spending", sym))
		b.WriteString(`<text class="chart-axis" `)
		fmt.Fprintf(&b, `x="%.1f" y="%.1f" text-anchor="middle">%s</text>`, slotX+slotW/2, h-8, html.EscapeString(label))
	}
	for val, n := lo, 0; val <= hi && n < 10; val, n = val+step, n+1 {
		y := baseY - plotH*float64(val)/float64(hi)
		b.WriteString(`<line class="chart-grid" `)
		fmt.Fprintf(&b, `x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f"/>`, left, y, w-right, y)
		b.WriteString(`<text class="chart-axis" `)
		fmt.Fprintf(&b, `x="%.1f" y="%.1f" text-anchor="end">%s</text>`, left-7, y+3.5, html.EscapeString(compactMoney(val, sym)))
	}
	b.WriteString(`</svg>`)
	return template.HTML(b.String())
}

func renderFlowBar(x, baseY, barW, plotH float64, maxV, value int64, class, label, sym string) string {
	if value <= 0 {
		return ""
	}
	barH := plotH * float64(value) / float64(maxV)
	if barH < 1 {
		barH = 1
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<rect class="%s" x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="3"><title>%s: %s</title></rect>`,
		class, x, baseY-barH, barW, barH, html.EscapeString(label), html.EscapeString(money.Format(value, sym)))
	return b.String()
}
