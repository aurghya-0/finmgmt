package money

import "testing"

func TestParse(t *testing.T) {
	cases := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"12", 1200, true},
		{"12.5", 1250, true},
		{"12.50", 1250, true},
		{"1,234.56", 123456, true},
		{"$99.99", 9999, true},
		{"-42", -4200, true},
		{"0.01", 1, true},
		{"1.234", 123, true},
		{"12+4.50", 1650, true},
		{"10*3", 3000, true},
		{"100/4", 2500, true},
		{"(1+2)*3", 900, true},
		{"2*(3.25-1)", 450, true},
		{"1200*18%", 21600, true},
		{"1200+18%", 141600, true},
		{"1200/3", 40000, true},
		{"", 0, false},
		{"abc", 0, false},
		{"1.2.3", 0, false},
		{"1+", 0, false},
		{"(1+2", 0, false},
		{"1/0", 0, false},
	}
	for _, c := range cases {
		got, err := Parse(c.in)
		if c.ok && err != nil {
			t.Errorf("Parse(%q) unexpected error: %v", c.in, err)
		}
		if !c.ok && err == nil {
			t.Errorf("Parse(%q) expected error, got %d", c.in, got)
		}
		if c.ok && got != c.want {
			t.Errorf("Parse(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestFormat(t *testing.T) {
	cases := []struct {
		cents  int64
		symbol string
		want   string
	}{
		{123456, "$", "$1,234.56"},
		{5, "$", "$0.05"},
		{0, "₹", "₹0.00"},
		{-50, "$", "-$0.50"},
		{123456789, "$", "$1,234,567.89"},
	}
	for _, c := range cases {
		if got := Format(c.cents, c.symbol); got != c.want {
			t.Errorf("Format(%d, %q) = %q, want %q", c.cents, c.symbol, got, c.want)
		}
	}
}

func TestSigned(t *testing.T) {
	if got := Signed(1200, "in", "$"); got != "+$12.00" {
		t.Errorf("Signed in = %q", got)
	}
	if got := Signed(1200, "out", "$"); got != "-$12.00" {
		t.Errorf("Signed out = %q", got)
	}
}

func TestKnown(t *testing.T) {
	if !Known("usd") {
		t.Error("usd should be known")
	}
	if Known("XYZ") {
		t.Error("XYZ should not be known")
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{"12.50", "1,234.56", "$99.99", "12+4.50", "(1+2)*3", "-5", "1/0", "", "abc", ".", "18%"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		_, _ = Parse(s)
	})
}

func FuzzEval(f *testing.F) {
	for _, s := range []string{"", "1", "1+2", "(1+2)*3", "1/0", "2*(3.25-1)", "1.2.3", "((((1))))"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		_, _ = Eval(s)
	})
}
