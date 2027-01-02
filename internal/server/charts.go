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

// renderSparkline draws a tiny trend line for KPI cards, oldest value first.
// class is "in" or "out" and selects the colour. It returns empty HTML when
// there is nothing meaningful to plot.
func renderSparkline(values []int64, class string) template.HTML {
	if len(values) < 2 {
		return ""
	}
	minV, maxV := values[0], values[0]
	for _, v := range values {
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
	}
	if minV == 0 && maxV == 0 {
		return ""
	}
	const w, h, pad = 140.0, 34.0, 4.0
	plotW, plotH := w-2*pad, h-2*pad
	pts := make([]string, 0, len(values))
	var lastX, lastY float64
	for i, v := range values {
		x := pad + plotW*float64(i)/float64(len(values)-1)
		y := pad + plotH/2
		if maxV != minV {
			y = pad + plotH*(1-float64(v-minV)/float64(maxV-minV))
		}
		pts = append(pts, fmt.Sprintf("%.1f,%.1f", x, y))
		lastX, lastY = x, y
	}
	cls := "out"
	if class == "in" {
		cls = "in"
	}
	var b strings.Builder
	b.WriteString(`<svg class="spark" viewBox="0 0 140 34" width="140" height="34" role="img" aria-hidden="true" focusable="false">`)
	fmt.Fprintf(&b, `<polyline class="spark-line spark-%s" points="%s"/>`, cls, strings.Join(pts, " "))
	fmt.Fprintf(&b, `<circle class="spark-dot spark-dot-%s" cx="%.1f" cy="%.1f" r="2.6"/>`, cls, lastX, lastY)
	b.WriteString(`</svg>`)
	return template.HTML(b.String())
}

// swatchClass cycles a 1-based swatch number into the six category colours.
func swatchClass(n int) int {
	n = (n - 1) % 6
	if n < 0 {
		n += 6
	}
	return n + 1
}

// renderCategoryDonut draws the spending split as a donut chart. Rows carry
// SharePct and Swatch values; each segment includes an accessible title.
func renderCategoryDonut(rows []categoryRow) template.HTML {
	if len(rows) == 0 {
		return template.HTML(`<p class="empty">No spending recorded this month.</p>`)
	}
	const (
		cx = 80.0
		cy = 80.0
		r  = 52.0
	)
	circ := 2 * math.Pi * r
	var b strings.Builder
	b.WriteString(`<svg class="donut-svg" viewBox="0 0 160 160" role="img" aria-label="Spending by category">`)
	fmt.Fprintf(&b, `<circle class="donut-track" cx="%.0f" cy="%.0f" r="%.0f"/>`, cx, cy, r)
	gap := 0.0
	if len(rows) > 1 {
		gap = 2.5
	}
	offset := 0.0
	for _, row := range rows {
		if row.SharePct <= 0 {
			continue
		}
		seg := circ * row.SharePct / 100
		draw := seg - gap
		if draw < 0.5 {
			draw = seg
		}
		fmt.Fprintf(&b, `<circle class="donut-seg seg-%d" cx="%.0f" cy="%.0f" r="%.0f" stroke-dasharray="%.2f %.2f" stroke-dashoffset="%.2f" transform="rotate(-90 %.0f %.0f)"><title>%s: %s (%s)</title></circle>`,
			swatchClass(row.Swatch), cx, cy, r, draw, circ-draw, -offset, cx, cy,
			html.EscapeString(row.Name), html.EscapeString(row.Total), html.EscapeString(row.Share))
		offset += seg
	}
	b.WriteString(`</svg>`)
	return template.HTML(b.String())
}

// dailyCell is one cell of the month's daily-spending heatmap.
type dailyCell struct {
	Day   string
	Class string
	Title string
}

// buildDailyCells lays out a month's daily spending as a Monday-first week
// grid with intensity levels 1-4 scaled to the busiest day. Padding cells at
// the start and end of the grid have class "heat-empty".
func buildDailyCells(month string, daily []int64, sym string, now time.Time) (cells []dailyCell, active, quiet int, avg, peak, peakDate string) {
	t, err := time.Parse("2006-01", month)
	if err != nil || len(daily) == 0 {
		return nil, 0, 0, "", "", ""
	}
	first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	lead := (int(first.Weekday()) + 6) % 7

	var maxDay, total int64
	peakIdx := -1
	for i, v := range daily {
		if v > 0 {
			active++
		} else {
			quiet++
		}
		total += v
		if v > maxDay {
			maxDay, peakIdx = v, i
		}
	}
	if active > 0 {
		avg = money.Format(total/int64(active), sym)
	}
	if peakIdx >= 0 {
		peak = money.Format(maxDay, sym)
		peakDate = fmt.Sprintf("%s %d", t.Format("Jan"), peakIdx+1)
	}

	empty := func(n int) {
		for i := 0; i < n; i++ {
			cells = append(cells, dailyCell{Class: "heat-cell heat-empty"})
		}
	}
	empty(lead)
	isCurrent := now.Year() == t.Year() && now.Month() == t.Month()
	for i, v := range daily {
		dayNum := i + 1
		dateLabel := fmt.Sprintf("%s %d", t.Format("Jan"), dayNum)
		c := dailyCell{Day: strconv.Itoa(dayNum), Class: "heat-cell heat-quiet", Title: dateLabel + " · no spending"}
		if v > 0 {
			level := 4
			if maxDay > 0 {
				level = int(math.Ceil(float64(v) / float64(maxDay) * 4))
			}
			level = min(max(level, 1), 4)
			c.Class = fmt.Sprintf("heat-cell heat-%d", level)
			c.Title = dateLabel + " · " + money.Format(v, sym)
		}
		if isCurrent && now.Day() == dayNum {
			c.Class += " today"
		}
		cells = append(cells, c)
	}
	empty((7 - (lead+len(daily))%7) % 7)
	return cells, active, quiet, avg, peak, peakDate
}
