package server

import (
	"strings"
	"testing"
	"time"

	"github.com/aurghya-0/finmgmt/internal/model"
)

func TestRenderSparkline(t *testing.T) {
	out := string(renderSparkline([]int64{100, 300, 200, 500}, "in"))
	for _, want := range []string{`<svg class="spark"`, `spark-line spark-in`, `spark-dot spark-dot-in`, `points="`} {
		if !strings.Contains(out, want) {
			t.Errorf("sparkline missing %q:\n%s", want, out)
		}
	}
	if got := string(renderSparkline([]int64{5, 5}, "out")); !strings.Contains(got, "spark-line spark-out") || !strings.Contains(got, "spark-dot-out") {
		t.Errorf("flat out sparkline = %s", got)
	}
	for _, tc := range []struct {
		values []int64
	}{
		{nil},
		{[]int64{10}},
		{[]int64{0, 0, 0}},
	} {
		if got := renderSparkline(tc.values, "in"); got != "" {
			t.Errorf("renderSparkline(%v) = %q, want empty", tc.values, got)
		}
	}
}

func TestRenderCategoryDonut(t *testing.T) {
	rows := []categoryRow{
		{Name: "Housing", Total: "$1,200.00", Share: "66%", SharePct: 66.7, Swatch: 1},
		{Name: "Food & <drink>", Total: "$300.00", Share: "17%", SharePct: 16.7, Swatch: 2},
		{Name: "Empty", Total: "$0.00", Share: "0%", SharePct: 0, Swatch: 3},
	}
	out := string(renderCategoryDonut(rows))
	for _, want := range []string{
		`<svg class="donut-svg"`, `role="img"`, `donut-track`,
		`donut-seg seg-1`, `donut-seg seg-2`,
		`<title>Housing: $1,200.00 (66%)</title>`,
		`Food &amp; &lt;drink&gt;`,
		`stroke-dasharray="`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("donut missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "donut-seg seg-3") {
		t.Errorf("zero-share row should be skipped:\n%s", out)
	}
	if strings.Contains(out, "<script") || strings.Contains(out, "ZgotmplZ") {
		t.Errorf("donut contains unsafe output: %s", out)
	}
	if empty := string(renderCategoryDonut(nil)); !strings.Contains(empty, "No spending recorded") {
		t.Errorf("empty donut = %q", empty)
	}
}

func TestBuildDailyCells(t *testing.T) {
	daily := make([]int64, 31) // March 2027 starts on a Monday
	daily[0] = 100_00
	daily[4] = 50_00
	daily[9] = 10_00
	now := time.Date(2027, 3, 5, 12, 0, 0, 0, time.UTC)

	cells, active, quiet, avg, peak, peakDate := buildDailyCells("2027-03", daily, "$", now)
	if len(cells) != 35 { // 31 days + 4 trailing padding cells
		t.Fatalf("cells = %d, want 35", len(cells))
	}
	if active != 3 || quiet != 28 {
		t.Errorf("active=%d quiet=%d, want 3 and 28", active, quiet)
	}
	if avg != "$53.33" || peak != "$100.00" || peakDate != "Mar 1" {
		t.Errorf("stats avg=%q peak=%q peakDate=%q", avg, peak, peakDate)
	}
	if cells[0].Class != "heat-cell heat-4" || cells[0].Day != "1" || cells[0].Title != "Mar 1 · $100.00" {
		t.Errorf("day 1 cell = %+v", cells[0])
	}
	if cells[4].Class != "heat-cell heat-2 today" {
		t.Errorf("today cell class = %q, want heat-2 plus today", cells[4].Class)
	}
	if cells[9].Class != "heat-cell heat-1" {
		t.Errorf("day 10 class = %q, want heat-1", cells[9].Class)
	}
	if cells[1].Class != "heat-cell heat-quiet" || cells[1].Title != "Mar 2 · no spending" {
		t.Errorf("quiet cell = %+v", cells[1])
	}
	for i := 31; i < 35; i++ {
		if cells[i].Class != "heat-cell heat-empty" || cells[i].Day != "" {
			t.Errorf("padding cell %d = %+v", i, cells[i])
		}
	}

	// A Friday-start month (January 2027) begins with four padding cells.
	jan := make([]int64, 31)
	cells, _, _, _, _, _ = buildDailyCells("2027-01", jan, "$", time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC))
	if len(cells) != 35 {
		t.Fatalf("january cells = %d, want 35", len(cells))
	}
	if cells[0].Class != "heat-cell heat-empty" || cells[4].Day != "1" {
		t.Errorf("january layout: cells[0]=%+v cells[4]=%+v", cells[0], cells[4])
	}
	if cells[4].Class != "heat-cell heat-quiet" {
		t.Errorf("january day 1 = %+v", cells[4])
	}

	if got, _, _, _, _, _ := buildDailyCells("bad", daily, "$", now); got != nil {
		t.Errorf("invalid month returned cells: %v", got)
	}
	if got, _, _, _, _, _ := buildDailyCells("2027-03", nil, "$", now); got != nil {
		t.Errorf("empty daily returned cells: %v", got)
	}
}

func TestMonthDelta(t *testing.T) {
	cases := []struct {
		cur, prev int64
		upIsGood  bool
		wantText  string
		wantClass string
	}{
		{120_00, 100_00, true, "+$20.00 vs Feb", "pos"},
		{80_00, 100_00, true, "-$20.00 vs Feb", "neg"},
		{120_00, 100_00, false, "+$20.00 vs Feb", "neg"},
		{80_00, 100_00, false, "-$20.00 vs Feb", "pos"},
		{100_00, 100_00, true, "No change vs Feb", "muted"},
	}
	for _, c := range cases {
		text, class := monthDelta(c.cur, c.prev, "Feb", "$", c.upIsGood)
		if text != c.wantText || class != c.wantClass {
			t.Errorf("monthDelta(%d,%d,up=%v) = %q,%q want %q,%q",
				c.cur, c.prev, c.upIsGood, text, class, c.wantText, c.wantClass)
		}
	}
}

func TestBuildDonutRows(t *testing.T) {
	items := []model.CategoryTotal{
		{Category: "Housing", Total: 500_00},
		{Category: "Groceries", Total: 200_00},
		{Category: "Dining", Total: 100_00},
		{Category: "Transport", Total: 100_00},
		{Category: "Utilities", Total: 50_00},
		{Category: "Health", Total: 30_00},
		{Category: "Shopping", Total: 20_00},
	}
	rows := buildDonutRows(items, 1000_00, "$", 5)
	if len(rows) != 6 {
		t.Fatalf("rows = %d, want 6 (top 5 + Other)", len(rows))
	}
	if rows[0].Name != "Housing" || rows[0].Share != "50%" || rows[0].Swatch != 1 {
		t.Errorf("first row = %+v", rows[0])
	}
	if rows[5].Name != "Other" || rows[5].Total != "$50.00" || rows[5].Share != "5%" || rows[5].Swatch != 6 {
		t.Errorf("Other row = %+v", rows[5])
	}
	var sum float64
	for _, r := range rows {
		sum += r.SharePct
	}
	if sum < 99.9 || sum > 100.1 {
		t.Errorf("shares sum to %.2f, want 100", sum)
	}

	// Fewer categories than the limit are left untouched.
	small := buildDonutRows(items[:2], 700_00, "$", 5)
	if len(small) != 2 || small[0].Swatch != 1 || small[1].Swatch != 2 {
		t.Errorf("small rows = %+v", small)
	}
}
