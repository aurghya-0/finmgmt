package model

import "testing"

func TestMonthSummaryNet(t *testing.T) {
	cases := []struct {
		in, out, want int64
	}{
		{0, 0, 0},
		{100_00, 40_00, 60_00},
		{40_00, 100_00, -60_00},
	}
	for _, c := range cases {
		m := MonthSummary{Month: "2027-01", Income: c.in, Expense: c.out}
		if got := m.Net(); got != c.want {
			t.Errorf("Net(%d, %d) = %d, want %d", c.in, c.out, got, c.want)
		}
	}
}

func TestBudgetRemaining(t *testing.T) {
	cases := []struct {
		amount, spent, want int64
	}{
		{400_00, 0, 400_00},
		{400_00, 125_50, 274_50},
		{400_00, 500_00, -100_00},
	}
	for _, c := range cases {
		b := Budget{Amount: c.amount, Spent: c.spent}
		if got := b.Remaining(); got != c.want {
			t.Errorf("Remaining(%d, %d) = %d, want %d", c.amount, c.spent, got, c.want)
		}
	}
}

func TestGoalRemaining(t *testing.T) {
	cases := []struct {
		target, saved, want int64
	}{
		{2000_00, 0, 2000_00},
		{2000_00, 450_00, 1550_00},
		{2000_00, 2000_00, 0},
		{2000_00, 2500_00, 0},
	}
	for _, c := range cases {
		g := Goal{Target: c.target, Saved: c.saved}
		if got := g.Remaining(); got != c.want {
			t.Errorf("Remaining(%d, %d) = %d, want %d", c.target, c.saved, got, c.want)
		}
	}
}
