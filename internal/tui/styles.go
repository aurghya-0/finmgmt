package tui

import "github.com/charmbracelet/lipgloss"

var (
	colorAccent = lipgloss.Color("212")
	colorBorder = lipgloss.Color("238")
	colorMuted  = lipgloss.Color("242")
	colorGood   = lipgloss.Color("42")
	colorBad    = lipgloss.Color("203")
	colorWarn   = lipgloss.Color("214")

	styleTitle       = lipgloss.NewStyle().Bold(true).Foreground(colorAccent)
	styleMuted       = lipgloss.NewStyle().Foreground(colorMuted)
	styleLabel       = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("252"))
	styleAccentLabel = lipgloss.NewStyle().Bold(true).Foreground(colorAccent)
	styleGood        = lipgloss.NewStyle().Foreground(colorGood)
	styleBad         = lipgloss.NewStyle().Foreground(colorBad)
	styleWarn        = lipgloss.NewStyle().Foreground(colorWarn)
	styleErr         = lipgloss.NewStyle().Bold(true).Foreground(colorBad)
	styleMenu        = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	styleMenuActive  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("231")).Background(lipgloss.Color("62"))
	styleTableHeader = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("245"))
	styleSelected    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("231")).Background(lipgloss.Color("62"))
	styleHelp        = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	styleHelpBar     = lipgloss.NewStyle().Background(lipgloss.Color("236")).Foreground(lipgloss.Color("250"))
	stylePanelBorder = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colorBorder)
	styleCardBorder  = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colorBorder)
)
