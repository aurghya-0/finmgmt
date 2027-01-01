package calc

import (
	"math/big"
	"testing"
)

func TestEvalExpressions(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"1+2", "3"},
		{"12.5*2", "25"},
		{"(1+2)*3", "9"},
		{"10/4", "2.5"},
		{"100/3", "33.333333"},
		{"1,200.50 + 3", "1203.5"},
		{"-5 + 2", "-3"},
		{"+5", "5"},
		{"$1,200/4", "300"},
		{"10/3*3", "10"},
		{"2*(3.25-1)", "4.5"},
		{"1200 + 18%", "1416"},
		{"1200 - 10%", "1080"},
		{"1200 * 18%", "216"},
		{"1200 / 3", "400"},
		{"50%", "0.5"},
		{"100 + (10%)", "110"},
		{"100 + 10% + 10%", "121"},
		{"10% * 200", "20"},
		{"-200 * 10%", "-20"},
		{"1200 + 18% - 5", "1411"},
		{"12 ÷ 4", "3"},
		{"12 × 4", "48"},
	}
	for _, c := range cases {
		v, err := Eval(nil, c.in)
		if err != nil {
			t.Errorf("Eval(%q) error: %v", c.in, err)
			continue
		}
		if got := Format(v); got != c.want {
			t.Errorf("Eval(%q) = %s, want %s", c.in, got, c.want)
		}
	}
}

func TestEvalVariablesAndAssignments(t *testing.T) {
	env := Env{}
	if v, err := Eval(env, "total = 1200/3"); err != nil || Format(v) != "400" {
		t.Fatalf("assignment = %v, %v", v, err)
	}
	if v, err := Eval(env, "total*3"); err != nil || Format(v) != "1200" {
		t.Fatalf("variable use = %v, %v", v, err)
	}
	if v, err := Eval(env, "TOTAL + 10%"); err != nil || Format(v) != "440" {
		t.Fatalf("case-insensitive variable = %v, %v", v, err)
	}
	if _, err := Eval(nil, "x=1"); err == nil {
		t.Error("assignment without env should fail")
	}
	if _, err := Eval(env, "1 = 2"); err == nil {
		t.Error("invalid assignment target should fail")
	}
	if _, err := Eval(env, "missing+1"); err == nil {
		t.Error("unknown variable should fail")
	}
}

func TestEvalErrors(t *testing.T) {
	for _, in := range []string{
		"", "   ", "1+", "(1+2", "1+2)", "1/0", "1.2.3", "abc", "12abc",
		"1,2,", "()", "1..2", "x=", "=5",
	} {
		if _, err := Eval(Env{}, in); err == nil {
			t.Errorf("Eval(%q) should fail", in)
		}
	}
}

func TestFormatAndRound(t *testing.T) {
	cases := []struct {
		r    *big.Rat
		want string
	}{
		{big.NewRat(1, 3), "0.333333"},
		{big.NewRat(2, 3), "0.666667"},
		{big.NewRat(-2, 3), "-0.666667"},
		{big.NewRat(1234, 100), "12.34"},
		{big.NewRat(1000, 100), "10"},
		{big.NewRat(-1, 10000000), "0"},
		{nil, "0"},
	}
	for _, c := range cases {
		if got := Format(c.r); got != c.want {
			t.Errorf("Format(%v) = %q, want %q", c.r, got, c.want)
		}
	}
	if got, ok := RoundInt64(big.NewRat(5, 2)); !ok || got != 3 {
		t.Errorf("RoundInt64(2.5) = %d, %v", got, ok)
	}
	if got, ok := RoundInt64(big.NewRat(-5, 2)); !ok || got != -3 {
		t.Errorf("RoundInt64(-2.5) = %d, %v", got, ok)
	}
	if got, ok := RoundInt64(big.NewRat(1, 3)); !ok || got != 0 {
		t.Errorf("RoundInt64(1/3) = %d, %v", got, ok)
	}
}

func FuzzEval(f *testing.F) {
	for _, s := range []string{
		"1+2", "1200/3", "10%", "x=5", "((((1))))", "1/0", "1.2.3", "", "12abc", "(",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		// Must never panic or hang; values are allowed to fail.
		_, _ = Eval(Env{"x": big.NewRat(2, 1)}, s)
	})
}
