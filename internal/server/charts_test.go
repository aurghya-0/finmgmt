package server

import (
	"strings"
	"testing"

	"github.com/aurghya-0/finmgmt/internal/model"
)

func TestCompactMoney(t *testing.T) {
	cases := []struct {
		cents int64
		want  string
	}{
		{95000, "$950"},
		{120000, "$1.2k"},
		{125000, "$1.25k"},
		{123456789, "$1.23m"},
		{-120000, "-$1.2k"},
	}
	for _, c := range cases {
		if got := compactMoney(c.cents, "$"); got != c.want {
			t.Errorf("compactMoney(%d) = %q, want %q", c.cents, got, c.want)
		}
	}
}

func TestRenderNetWorthChart(t *testing.T) {
	points := []model.MonthPoint{
		{Month: "2026-10", Worth: 100000},
		{Month: "2026-11", Worth: 125000},
		{Month: "2026-12", Worth: 110000},
		{Month: "2027-01", Worth: 150000},
	}
	out := string(renderNetWorthChart(points, "$", "January 2027"))
	for _, want := range []string{`<svg class="chart"`, `role="img"`, `chart-line`, `chart-area`, `chart-dot-last`, `>Oct<`, `>Jan<`, `>$2k<`, `<title id="nwChartTitle">Net worth over the last 4 months</title>`} {
		if !strings.Contains(out, want) {
			t.Errorf("net worth chart missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "ZgotmplZ") || strings.Contains(out, "<script") {
		t.Errorf("net worth chart contains unsafe output: %s", out)
	}
	if empty := string(renderNetWorthChart(nil, "$", "January 2027")); !strings.Contains(empty, "No net worth history") {
		t.Errorf("empty net worth chart = %q", empty)
	}
}

func TestRenderCashFlowChart(t *testing.T) {
	months := []model.MonthSummary{
		{Month: "2026-11", Income: 300000, Expense: 120000},
		{Month: "2026-12", Income: 280000, Expense: 150000},
		{Month: "2027-01", Income: 310000, Expense: 90000},
	}
	out := string(renderCashFlowChart(months, "$"))
	for _, want := range []string{`<svg class="chart"`, `chart-bar-in`, `chart-bar-out`, `<title>Jan income: $3,100.00</title>`, `<title>Jan spending: $900.00</title>`, `>$4k<`} {
		if !strings.Contains(out, want) {
			t.Errorf("cash flow chart missing %q:\n%s", want, out)
		}
	}
	if empty := string(renderCashFlowChart([]model.MonthSummary{{Month: "2027-01"}}, "$")); !strings.Contains(empty, "No income or spending") {
		t.Errorf("zero cash flow chart = %q", empty)
	}
}
