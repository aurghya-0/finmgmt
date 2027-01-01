// Package money parses and formats monetary amounts.
// Amounts are stored as integer cents to avoid floating point errors.
package money

import (
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"

	"github.com/aurghya-0/finmgmt/internal/calc"
)

var symbols = map[string]string{
	"USD": "$",
	"EUR": "€",
	"GBP": "£",
	"INR": "₹",
	"JPY": "¥",
	"CAD": "CA$",
	"AUD": "A$",
	"CHF": "CHF ",
	"CNY": "¥",
	"BRL": "R$",
}

// Symbol returns the display symbol for a currency code.
func Symbol(code string) string {
	if s, ok := symbols[strings.ToUpper(code)]; ok {
		return s
	}
	if code == "" {
		return "$"
	}
	return code + " "
}

// Known reports whether code has a display symbol.
func Known(code string) bool {
	_, ok := symbols[strings.ToUpper(code)]
	return ok
}

// Codes returns the supported currency codes, sorted.
func Codes() []string {
	codes := make([]string, 0, len(symbols))
	for code := range symbols {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	return codes
}

// Parse converts a human amount to cents. It accepts plain numbers
// ("1,234.56") and simple arithmetic ("12.50*3+4.99").
func Parse(s string) (int64, error) {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, ",", "")
	s = strings.ReplaceAll(s, "_", "")
	s = strings.ReplaceAll(s, "$", "")
	if s == "" {
		return 0, fmt.Errorf("invalid amount %q", s)
	}
	return Eval(s)
}

// Eval evaluates an arithmetic expression in major units (+, -, *, /,
// parentheses and percentages) and returns the rounded result in cents.
func Eval(s string) (int64, error) {
	r, err := calc.Eval(nil, s)
	if err != nil {
		return 0, fmt.Errorf("invalid amount %q", s)
	}
	cents := new(big.Rat).Mul(r, big.NewRat(100, 1))
	v, ok := calc.RoundInt64(cents)
	if !ok {
		return 0, fmt.Errorf("invalid amount %q", s)
	}
	return v, nil
}

// Format renders cents as e.g. "$1,234.56".
func Format(cents int64, symbol string) string {
	neg := cents < 0
	if neg {
		cents = -cents
	}
	whole := strconv.FormatInt(cents/100, 10)
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	out := fmt.Sprintf("%s%s.%02d", symbol, b.String(), cents%100)
	if neg {
		out = "-" + out
	}
	return out
}

// Signed formats an amount with a leading + or - depending on direction.
func Signed(cents int64, direction, symbol string) string {
	if direction == "in" {
		return "+" + Format(cents, symbol)
	}
	return "-" + Format(cents, symbol)
}
