package main

import (
	"strings"
	"testing"
)

func TestApplySGR(t *testing.T) {
	var st styleState

	applySGR(&st, "1;31")
	if !st.bold || st.fg != palette(1) {
		t.Fatalf("bold+red = %+v", st)
	}

	applySGR(&st, "22")
	if st.bold {
		t.Error("22 should clear bold")
	}

	applySGR(&st, "38;5;196")
	if st.fg != palette(196) {
		t.Errorf("256-color fg = %q", st.fg)
	}

	applySGR(&st, "48;2;4;5;6")
	if st.bg != "#040506" {
		t.Errorf("truecolor bg = %q", st.bg)
	}

	applySGR(&st, "39;49")
	if st.fg != "" || st.bg != "" {
		t.Errorf("default colors not reset: %+v", st)
	}

	applySGR(&st, "30;44;91;102")
	if st.fg != palette(9) || st.bg != palette(10) {
		t.Errorf("bright colors = %+v", st)
	}

	applySGR(&st, "41")
	if st.bg != palette(1) {
		t.Errorf("bg 41 = %q", st.bg)
	}

	applySGR(&st, "38;5")
	if st.fg != palette(9) {
		t.Errorf("incomplete sequence changed fg: %q", st.fg)
	}

	applySGR(&st, "")
	if st != (styleState{}) {
		t.Errorf("empty SGR did not reset: %+v", st)
	}
}

func TestParseLine(t *testing.T) {
	runs := parseLine("a \x1b[31mred\x1b[1mB\x1b[0m b")
	if len(runs) != 4 {
		t.Fatalf("got %d runs: %+v", len(runs), runs)
	}
	var text strings.Builder
	for _, r := range runs {
		text.WriteString(r.text)
	}
	if text.String() != "a redB b" {
		t.Errorf("text = %q", text.String())
	}
	if runs[1].fg != palette(1) || runs[1].bold {
		t.Errorf("red run = %+v", runs[1])
	}
	if runs[2].bold != true || runs[2].fg != palette(1) {
		t.Errorf("bold run = %+v", runs[2])
	}
	if runs[3].fg != "" || runs[3].bold {
		t.Errorf("reset run = %+v", runs[3])
	}
}

func TestPalette(t *testing.T) {
	cases := map[int]string{
		0:   "#1e1e2e",
		16:  "#000000",
		232: "#080808",
		255: "#eeeeee",
		300: "#ffffff",
	}
	for n, want := range cases {
		if got := palette(n); got != want {
			t.Errorf("palette(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestVisibleWidth(t *testing.T) {
	if got := visibleWidth("\x1b[31mhello\x1b[0m"); got != 5 {
		t.Errorf("visibleWidth = %d, want 5", got)
	}
	if got := visibleWidth("plain"); got != 5 {
		t.Errorf("visibleWidth plain = %d, want 5", got)
	}
}

func TestEsc(t *testing.T) {
	if got := esc("a&<b>"); got != "a&amp;&lt;b&gt;" {
		t.Errorf("esc = %q", got)
	}
}

func TestAnsiToSVG(t *testing.T) {
	svg := ansiToSVG("\x1b[1;31mhi\x1b[0m & <there>\nsecond line", "Title & Co")
	for _, want := range []string{
		`<svg xmlns="http://www.w3.org/2000/svg"`,
		`viewBox=`,
		`font-weight="bold"`,
		`>hi</text>`,
		`&amp; &lt;there&gt;`,
		`second line`,
		`Title &amp; Co`,
		`</svg>`,
	} {
		if !strings.Contains(svg, want) {
			t.Errorf("SVG missing %q", want)
		}
	}
}
