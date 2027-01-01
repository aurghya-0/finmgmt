// Package calc evaluates calculator expressions with exact rational
// arithmetic. It supports +, -, *, /, parentheses, unary signs, percentages,
// variables (x = expression) and a persistent environment map.
package calc

import (
	"errors"
	"fmt"
	"math/big"
	"strings"
	"unicode"
)

// Env maps variable names (case-insensitive) to values. The special name "ans"
// is conventionally updated by callers to the last displayed result.
type Env map[string]*big.Rat

const (
	maxInputLen = 1024
	maxDepth    = 64
)

// Eval evaluates input. When input is an assignment ("name = expression") the
// value is stored in env and returned; env must be non-nil for assignments.
func Eval(env Env, input string) (*big.Rat, error) {
	input = normalize(input)
	if input == "" {
		return nil, errors.New("empty expression")
	}
	if len([]rune(input)) > maxInputLen {
		return nil, errors.New("expression is too long")
	}
	if eq := strings.IndexRune(input, '='); eq >= 0 {
		name := strings.TrimSpace(input[:eq])
		rhs := strings.TrimSpace(input[eq+1:])
		if !validIdent(name) {
			return nil, fmt.Errorf("invalid variable name %q", name)
		}
		if env == nil {
			return nil, errors.New("assignment is not allowed here")
		}
		v, err := evalExpr(env, rhs)
		if err != nil {
			return nil, err
		}
		env[strings.ToLower(name)] = v
		return v, nil
	}
	return evalExpr(env, input)
}

func evalExpr(env Env, input string) (*big.Rat, error) {
	if input == "" {
		return nil, errors.New("empty expression")
	}
	p := &parser{src: []rune(input), env: env}
	v, err := p.expr()
	if err != nil {
		return nil, err
	}
	if c := p.peek(); c != 0 {
		return nil, fmt.Errorf("unexpected %q", c)
	}
	return v.r, nil
}

// normalize strips currency symbols, normalises common multiplication and
// division signs and trims whitespace.
func normalize(s string) string {
	s = strings.NewReplacer("×", "*", "÷", "/", "−", "-").Replace(s)
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '$', '€', '£', '₹', '¥':
			continue
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

type parser struct {
	src   []rune
	pos   int
	env   Env
	depth int
}

type val struct {
	r   *big.Rat
	pct bool // the expression represents a percentage (e.g. 10%)
}

func (p *parser) peek() rune {
	for p.pos < len(p.src) {
		switch p.src[p.pos] {
		case ' ', '\t', '\n', '\r':
			p.pos++
			continue
		}
		break
	}
	if p.pos >= len(p.src) {
		return 0
	}
	return p.src[p.pos]
}

func (p *parser) expr() (val, error) {
	v, err := p.term()
	if err != nil {
		return val{}, err
	}
	for {
		var op rune
		switch c := p.peek(); c {
		case '+', '-':
			op = c
			p.pos++
		default:
			return v, nil
		}
		rhs, err := p.term()
		if err != nil {
			return val{}, err
		}
		delta := new(big.Rat).Set(rhs.r)
		if rhs.pct {
			delta.Mul(v.r, rhs.r)
		}
		out := new(big.Rat).Set(v.r)
		if op == '+' {
			out.Add(v.r, delta)
		} else {
			out.Sub(v.r, delta)
		}
		v = val{r: out}
	}
}

func (p *parser) term() (val, error) {
	v, err := p.factor()
	if err != nil {
		return val{}, err
	}
	for {
		var op rune
		switch c := p.peek(); c {
		case '*', '/':
			op = c
			p.pos++
		default:
			return v, nil
		}
		rhs, err := p.factor()
		if err != nil {
			return val{}, err
		}
		out := new(big.Rat)
		if op == '*' {
			out.Mul(v.r, rhs.r)
		} else {
			if rhs.r.Sign() == 0 {
				return val{}, errors.New("division by zero")
			}
			out.Quo(v.r, rhs.r)
		}
		v = val{r: out}
	}
}

func (p *parser) factor() (val, error) {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > maxDepth {
		return val{}, errors.New("expression is nested too deeply")
	}
	switch c := p.peek(); c {
	case '+':
		p.pos++
		return p.factor()
	case '-':
		p.pos++
		v, err := p.factor()
		if err != nil {
			return val{}, err
		}
		return val{r: new(big.Rat).Neg(v.r), pct: v.pct}, nil
	}
	v, err := p.primary()
	if err != nil {
		return val{}, err
	}
	for p.peek() == '%' {
		p.pos++
		v = val{r: new(big.Rat).Quo(v.r, big.NewRat(100, 1)), pct: true}
	}
	return v, nil
}

func (p *parser) primary() (val, error) {
	c := p.peek()
	switch {
	case c == 0:
		return val{}, errors.New("unexpected end of expression")
	case c == '(':
		p.pos++
		v, err := p.expr()
		if err != nil {
			return val{}, err
		}
		if p.peek() != ')' {
			return val{}, errors.New("missing closing parenthesis")
		}
		p.pos++
		return v, nil
	case c >= '0' && c <= '9' || c == '.':
		return p.number()
	case unicode.IsLetter(c) || c == '_':
		start := p.pos
		for p.pos < len(p.src) {
			r := p.src[p.pos]
			if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
				p.pos++
				continue
			}
			break
		}
		name := string(p.src[start:p.pos])
		if p.env == nil {
			return val{}, fmt.Errorf("unknown variable %q", name)
		}
		v, ok := p.env[strings.ToLower(name)]
		if !ok || v == nil {
			return val{}, fmt.Errorf("unknown variable %q", name)
		}
		return val{r: new(big.Rat).Set(v)}, nil
	default:
		return val{}, fmt.Errorf("unexpected %q", c)
	}
}

func (p *parser) number() (val, error) {
	start := p.pos
	var digits, frac strings.Builder
	seenDot := false
	for p.pos < len(p.src) {
		c := p.src[p.pos]
		switch {
		case c >= '0' && c <= '9':
			if seenDot {
				frac.WriteRune(c)
			} else {
				digits.WriteRune(c)
			}
			p.pos++
		case c == ',':
			// Thousands separator between digits.
			if p.pos+1 < len(p.src) && p.src[p.pos+1] >= '0' && p.src[p.pos+1] <= '9' {
				p.pos++
				continue
			}
			return val{}, fmt.Errorf("unexpected %q", c)
		case c == '.' && !seenDot:
			seenDot = true
			p.pos++
		default:
			goto done
		}
	}
done:
	if p.pos == start || (digits.Len() == 0 && frac.Len() == 0) {
		return val{}, errors.New("invalid number")
	}
	if digits.Len() == 0 {
		digits.WriteByte('0')
	}
	num, ok := new(big.Int).SetString(digits.String()+frac.String(), 10)
	if !ok {
		return val{}, errors.New("invalid number")
	}
	den := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(frac.Len())), nil)
	return val{r: new(big.Rat).SetFrac(num, den)}, nil
}

func validIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if i == 0 {
			if !unicode.IsLetter(r) && r != '_' {
				return false
			}
			continue
		}
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			return false
		}
	}
	return true
}

// Format renders r as a decimal with up to six fractional digits, rounded
// half away from zero and trimmed of trailing zeros.
func Format(r *big.Rat) string {
	if r == nil {
		return "0"
	}
	const scale = 1_000_000
	num := new(big.Int).Abs(r.Num())
	den := r.Denom()
	scaled := new(big.Int).Mul(num, big.NewInt(scale))
	q, rem := new(big.Int).QuoRem(scaled, den, new(big.Int))
	if new(big.Int).Lsh(rem, 1).Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if q.Sign() == 0 {
		return "0"
	}
	whole, frac := new(big.Int).QuoRem(q, big.NewInt(scale), new(big.Int))
	out := whole.String()
	if frac.Sign() != 0 {
		fd := frac.String()
		fd = strings.Repeat("0", 6-len(fd)) + fd
		fd = strings.TrimRight(fd, "0")
		if fd != "" {
			out += "." + fd
		}
	}
	if r.Sign() < 0 {
		out = "-" + out
	}
	return out
}

// RoundInt64 rounds r to the nearest integer, ties away from zero.
func RoundInt64(r *big.Rat) (int64, bool) {
	if r == nil {
		return 0, true
	}
	num := new(big.Int).Abs(r.Num())
	den := r.Denom()
	q, rem := new(big.Int).QuoRem(num, den, new(big.Int))
	if new(big.Int).Lsh(rem, 1).Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if r.Sign() < 0 {
		q.Neg(q)
	}
	if !q.IsInt64() {
		return 0, false
	}
	return q.Int64(), true
}
