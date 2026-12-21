// Package money parses and formats monetary amounts.
// Amounts are stored as integer cents to avoid floating point errors.
package money

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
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

// Eval evaluates a small arithmetic expression in major units
// (+, -, *, / and parentheses) and returns the rounded result in cents.
func Eval(s string) (int64, error) {
	p := &exprParser{src: []rune(s)}
	v, err := p.expr()
	if err != nil {
		return 0, fmt.Errorf("invalid amount %q", s)
	}
	if p.peek() != 0 {
		return 0, fmt.Errorf("invalid amount %q", s)
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("invalid amount %q", s)
	}
	return int64(math.Round(v * 100)), nil
}

type exprParser struct {
	src []rune
	pos int
}

func (p *exprParser) skipSpace() {
	for p.pos < len(p.src) && (p.src[p.pos] == ' ' || p.src[p.pos] == '\t') {
		p.pos++
	}
}

// peek returns the next non-space rune, or 0 at the end.
func (p *exprParser) peek() rune {
	p.skipSpace()
	if p.pos >= len(p.src) {
		return 0
	}
	return p.src[p.pos]
}

func (p *exprParser) expr() (float64, error) {
	v, err := p.term()
	if err != nil {
		return 0, err
	}
	for {
		switch p.peek() {
		case '+':
			p.pos++
			t, err := p.term()
			if err != nil {
				return 0, err
			}
			v += t
		case '-':
			p.pos++
			t, err := p.term()
			if err != nil {
				return 0, err
			}
			v -= t
		default:
			return v, nil
		}
	}
}

func (p *exprParser) term() (float64, error) {
	v, err := p.factor()
	if err != nil {
		return 0, err
	}
	for {
		switch p.peek() {
		case '*':
			p.pos++
			f, err := p.factor()
			if err != nil {
				return 0, err
			}
			v *= f
		case '/':
			p.pos++
			f, err := p.factor()
			if err != nil {
				return 0, err
			}
			if f == 0 {
				return 0, fmt.Errorf("division by zero")
			}
			v /= f
		default:
			return v, nil
		}
	}
}

func (p *exprParser) factor() (float64, error) {
	c := p.peek()
	switch {
	case c == '-':
		p.pos++
		v, err := p.factor()
		return -v, err
	case c == '+':
		p.pos++
		return p.factor()
	case c == '(':
		p.pos++
		v, err := p.expr()
		if err != nil {
			return 0, err
		}
		if p.peek() != ')' {
			return 0, fmt.Errorf("missing closing parenthesis")
		}
		p.pos++
		return v, nil
	case c >= '0' && c <= '9' || c == '.':
		start := p.pos
		for p.pos < len(p.src) && (p.src[p.pos] >= '0' && p.src[p.pos] <= '9' || p.src[p.pos] == '.') {
			p.pos++
		}
		return strconv.ParseFloat(string(p.src[start:p.pos]), 64)
	default:
		if p.pos >= len(p.src) {
			return 0, fmt.Errorf("unexpected end of expression")
		}
		return 0, fmt.Errorf("unexpected %q", p.src[p.pos])
	}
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
