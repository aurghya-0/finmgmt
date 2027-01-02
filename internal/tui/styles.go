package tui

import "github.com/charmbracelet/lipgloss"

// Supported theme names, stored in the "theme" setting.
const (
	themeDefault      = "default"
	themeHighContrast = "high-contrast"
	themeMono         = "mono"
)

var themeNames = []string{themeDefault, themeHighContrast, themeMono}

// Shared styles, rebuilt by applyTheme. Code elsewhere in the package refers
// to these variables directly.
var (
	styleTitle       lipgloss.Style
	styleMuted       lipgloss.Style
	styleLabel       lipgloss.Style
	styleAccentLabel lipgloss.Style
	styleGood        lipgloss.Style
	styleBad         lipgloss.Style
	styleWarn        lipgloss.Style
	styleErr         lipgloss.Style
	styleMenu        lipgloss.Style
	styleMenuActive  lipgloss.Style
	styleTableHeader lipgloss.Style
	styleSelected    lipgloss.Style
	styleHelp        lipgloss.Style
	styleHelpBar     lipgloss.Style
	stylePanelBorder lipgloss.Style
	styleCardBorder  lipgloss.Style

	// Chart styles: unfilled bar track and the four daily-spending heatmap
	// levels (low to high).
	styleTrack lipgloss.Style
	styleHeat1 lipgloss.Style
	styleHeat2 lipgloss.Style
	styleHeat3 lipgloss.Style
	styleHeat4 lipgloss.Style
)

func init() { applyTheme(themeDefault) }

// applyTheme rebuilds the shared styles for name. Unknown names fall back to
// the default theme. termenv already honours NO_COLOR, so no special handling
// is needed here for that environment variable.
func applyTheme(name string) {
	switch name {
	case themeHighContrast:
		applyHighContrastTheme()
	case themeMono:
		applyMonoTheme()
	default:
		applyDefaultTheme()
	}
}

func applyDefaultTheme() {
	colorAccent := lipgloss.Color("212")
	colorBorder := lipgloss.Color("238")
	colorMuted := lipgloss.Color("242")
	colorGood := lipgloss.Color("42")
	colorBad := lipgloss.Color("203")
	colorWarn := lipgloss.Color("214")

	styleTitle = lipgloss.NewStyle().Bold(true).Foreground(colorAccent)
	styleMuted = lipgloss.NewStyle().Foreground(colorMuted)
	styleLabel = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("252"))
	styleAccentLabel = lipgloss.NewStyle().Bold(true).Foreground(colorAccent)
	styleGood = lipgloss.NewStyle().Foreground(colorGood)
	styleBad = lipgloss.NewStyle().Foreground(colorBad)
	styleWarn = lipgloss.NewStyle().Foreground(colorWarn)
	styleErr = lipgloss.NewStyle().Bold(true).Foreground(colorBad)
	styleMenu = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	styleMenuActive = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("231")).Background(lipgloss.Color("62"))
	styleTableHeader = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("245"))
	styleSelected = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("231")).Background(lipgloss.Color("62"))
	styleHelp = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	styleHelpBar = lipgloss.NewStyle().Background(lipgloss.Color("236")).Foreground(lipgloss.Color("250"))
	stylePanelBorder = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colorBorder)
	styleCardBorder = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colorBorder)
	styleTrack = lipgloss.NewStyle().Foreground(lipgloss.Color("236"))
	styleHeat1 = lipgloss.NewStyle().Foreground(lipgloss.Color("95"))
	styleHeat2 = lipgloss.NewStyle().Foreground(lipgloss.Color("131"))
	styleHeat3 = lipgloss.NewStyle().Foreground(lipgloss.Color("167"))
	styleHeat4 = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("203"))
}

func applyHighContrastTheme() {
	colorAccent := lipgloss.Color("226") // yellow
	colorBorder := lipgloss.Color("250")
	colorMuted := lipgloss.Color("252")
	colorGood := lipgloss.Color("46")
	colorBad := lipgloss.Color("196")
	colorWarn := lipgloss.Color("226")
	colorText := lipgloss.Color("255")

	styleTitle = lipgloss.NewStyle().Bold(true).Foreground(colorAccent)
	styleMuted = lipgloss.NewStyle().Foreground(colorMuted)
	styleLabel = lipgloss.NewStyle().Bold(true).Foreground(colorText)
	styleAccentLabel = lipgloss.NewStyle().Bold(true).Foreground(colorAccent)
	styleGood = lipgloss.NewStyle().Bold(true).Foreground(colorGood)
	styleBad = lipgloss.NewStyle().Bold(true).Foreground(colorBad)
	styleWarn = lipgloss.NewStyle().Bold(true).Foreground(colorWarn)
	styleErr = lipgloss.NewStyle().Bold(true).Foreground(colorBad)
	styleMenu = lipgloss.NewStyle().Foreground(colorText)
	styleMenuActive = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("16")).Background(colorAccent)
	styleTableHeader = lipgloss.NewStyle().Bold(true).Underline(true).Foreground(colorText)
	styleSelected = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("16")).Background(colorAccent)
	styleHelp = lipgloss.NewStyle().Foreground(colorMuted)
	styleHelpBar = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("16")).Background(colorText)
	stylePanelBorder = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colorBorder)
	styleCardBorder = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colorBorder)
	styleTrack = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	styleHeat1 = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	styleHeat2 = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("208"))
	styleHeat3 = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("202"))
	styleHeat4 = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("196"))
}

// applyMonoTheme uses no colour at all; hierarchy comes from weight, underline
// and borders so the interface stays readable when colour is unavailable.
func applyMonoTheme() {
	plain := lipgloss.NewStyle()
	bold := lipgloss.NewStyle().Bold(true)
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder())

	styleTitle = bold.Copy()
	styleMuted = plain
	styleLabel = bold.Copy()
	styleAccentLabel = lipgloss.NewStyle().Bold(true).Underline(true)
	styleGood = plain
	styleBad = plain
	styleWarn = plain
	styleErr = bold.Copy()
	styleMenu = plain
	styleMenuActive = lipgloss.NewStyle().Bold(true).Underline(true)
	styleTableHeader = lipgloss.NewStyle().Bold(true).Underline(true)
	styleSelected = lipgloss.NewStyle().Bold(true).Underline(true)
	styleHelp = plain
	styleHelpBar = plain
	stylePanelBorder = box
	styleCardBorder = box
	styleTrack = plain
	styleHeat1 = plain
	styleHeat2 = plain
	styleHeat3 = plain
	styleHeat4 = bold.Copy()
}
