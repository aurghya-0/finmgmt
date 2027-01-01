package tui

import (
	"math/big"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/aurghya-0/finmgmt/internal/calc"
	"github.com/aurghya-0/finmgmt/internal/money"
)

type calcHistoryEntry struct {
	expr   string
	result string
}

// calcModel is the in-app calculator overlay. It keeps variables and history
// while the TUI is running.
type calcModel struct {
	open       bool
	env        calc.Env
	input      string
	preview    string
	previewVal *big.Rat
	previewErr string
	history    []calcHistoryEntry
	histIdx    int
}

func newCalc() calcModel {
	return calcModel{env: calc.Env{}, histIdx: -1}
}

func cloneCalcEnv(env calc.Env) calc.Env {
	out := make(calc.Env, len(env))
	for k, v := range env {
		out[k] = new(big.Rat).Set(v)
	}
	return out
}

func (c *calcModel) clearPreview() {
	c.preview, c.previewVal, c.previewErr = "", nil, ""
}

func (c *calcModel) refreshPreview() {
	c.clearPreview()
	if strings.TrimSpace(c.input) == "" {
		return
	}
	v, err := calc.Eval(cloneCalcEnv(c.env), c.input)
	if err != nil {
		c.previewErr = err.Error()
		return
	}
	c.preview = calc.Format(v)
	c.previewVal = v
}

func (c *calcModel) update(msg tea.KeyMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		c.open = false
		return nil
	case "enter":
		expr := strings.TrimSpace(c.input)
		if expr == "" {
			return nil
		}
		v, err := calc.Eval(c.env, c.input)
		if err != nil {
			c.previewErr = err.Error()
			return nil
		}
		c.env["ans"] = v
		c.history = append(c.history, calcHistoryEntry{expr: expr, result: calc.Format(v)})
		if len(c.history) > 50 {
			c.history = c.history[len(c.history)-50:]
		}
		c.input = ""
		c.histIdx = -1
		c.clearPreview()
		return nil
	case "backspace", "ctrl+h":
		r := []rune(c.input)
		if len(r) > 0 {
			c.input = string(r[:len(r)-1])
		}
		c.histIdx = -1
		c.refreshPreview()
		return nil
	case "ctrl+u":
		c.input = ""
		c.histIdx = -1
		c.clearPreview()
		return nil
	case "up":
		if len(c.history) == 0 {
			return nil
		}
		if c.histIdx < 0 {
			c.histIdx = len(c.history) - 1
		} else if c.histIdx > 0 {
			c.histIdx--
		}
		c.input = c.history[c.histIdx].expr
		c.refreshPreview()
		return nil
	case "down":
		if c.histIdx < 0 {
			return nil
		}
		if c.histIdx < len(c.history)-1 {
			c.histIdx++
			c.input = c.history[c.histIdx].expr
		} else {
			c.histIdx = -1
			c.input = ""
		}
		c.refreshPreview()
		return nil
	case " ":
		c.input += " "
		c.histIdx = -1
		c.refreshPreview()
		return nil
	}
	if msg.Type == tea.KeyRunes {
		c.input += string(msg.Runes)
		c.histIdx = -1
		c.refreshPreview()
	}
	return nil
}

func (c *calcModel) view(w, h int, sym string) string {
	var b strings.Builder
	b.WriteString(styleTitle.Render("Calculator"))
	b.WriteString("  " + styleMuted.Render("quick splits · + - * / ( ) % · x = expr · ans"))
	b.WriteString("\n\n")
	b.WriteString(styleAccentLabel.Render("> "))
	b.WriteString(c.input)
	b.WriteString(styleMuted.Render("▌"))
	b.WriteString("\n")
	if strings.TrimSpace(c.input) != "" {
		switch {
		case c.previewErr != "":
			b.WriteString(styleErr.Render("  ! " + c.previewErr))
		case c.preview != "":
			line := styleGood.Render("  = " + c.preview)
			if c.previewVal != nil {
				centsRat := new(big.Rat).Mul(c.previewVal, big.NewRat(100, 1))
				if cents, ok := calc.RoundInt64(centsRat); ok {
					line += "  " + styleMuted.Render("≈ "+money.Format(cents, sym))
				}
			}
			b.WriteString(line)
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(styleMuted.Render("History"))
	b.WriteString("\n")

	maxHist := h - 7
	if maxHist < 1 {
		maxHist = 1
	}
	start := 0
	if len(c.history) > maxHist {
		start = len(c.history) - maxHist
	}
	if len(c.history) == 0 {
		b.WriteString(styleMuted.Render("  No calculations yet. Try 1200/3 or 1200 + 18% and press enter."))
	}
	for _, entry := range c.history[start:] {
		b.WriteString("  " + truncate(entry.expr, w-24) + " " + styleMuted.Render("=") + " " + entry.result + "\n")
	}
	return fitLines(strings.TrimRight(b.String(), "\n"), h)
}
