package chart

import "testing"

func TestSparkline(t *testing.T) {
	cases := []struct {
		values []int64
		want   string
	}{
		{nil, ""},
		{[]int64{5}, "▁"},
		{[]int64{1, 2, 3}, "▁▄█"},
		{[]int64{3, 2, 1}, "█▄▁"},
		{[]int64{2, 2, 2}, "▁▁▁"},
	}
	for _, c := range cases {
		if got := Sparkline(c.values); got != c.want {
			t.Errorf("Sparkline(%v) = %q, want %q", c.values, got, c.want)
		}
	}
}
