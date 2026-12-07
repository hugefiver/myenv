package ui

import "charm.land/lipgloss/v2"

var (
	colBase     = lipgloss.Color("248")
	colMuted    = lipgloss.Color("242")
	colAccent   = lipgloss.Color("75")
	colOK       = lipgloss.Color("78")
	colWarn     = lipgloss.Color("214")
	colErr      = lipgloss.Color("203")
	colBgAlt    = lipgloss.Color("236")
	colSelBg    = lipgloss.Color("24")
	colSelBgDim = lipgloss.Color("236")
	colSelFg    = lipgloss.Color("255")
	colBorder   = lipgloss.Color("240")
	colBorderHi = lipgloss.Color("75")
	colCyan     = lipgloss.Color("44")

	stTabActive  = lipgloss.NewStyle().Foreground(lipgloss.Color("232")).Background(colAccent).Bold(true)
	stTabIdle    = lipgloss.NewStyle().Foreground(colMuted).Background(colBgAlt)
	stTabSummary = lipgloss.NewStyle().Foreground(colCyan).Background(colBgAlt)
	stTabBar     = lipgloss.NewStyle().Background(colBgAlt)

	stTitle      = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	stPlain      = lipgloss.NewStyle()
	stMuted      = lipgloss.NewStyle().Foreground(colMuted)
	stOK         = lipgloss.NewStyle().Foreground(colOK)
	stWarn       = lipgloss.NewStyle().Foreground(colWarn)
	stErr        = lipgloss.NewStyle().Foreground(colErr)
	stBase       = lipgloss.NewStyle().Foreground(colBase)
	stHelp       = lipgloss.NewStyle().Foreground(colMuted).Italic(true)
	stStatus     = lipgloss.NewStyle().Foreground(colBase).Background(colBgAlt).Padding(0, 1)
	stMark       = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	stSelMark    = lipgloss.NewStyle().Foreground(colSelFg).Bold(true)
	stSelName    = lipgloss.NewStyle().Foreground(colSelFg).Bold(true)
	stSelMarkDim = lipgloss.NewStyle().Foreground(colMuted).Bold(true)
	stSelNameDim = lipgloss.NewStyle().Foreground(colBase).Bold(true)
	stCyan       = lipgloss.NewStyle().Foreground(colCyan)

	stFrame = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colBorder).Padding(0, 1)
	stPane  = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colBorder).Padding(0, 1)
	stPaneA = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colBorderHi).Padding(0, 1)
)

func delayStyle(delay int) lipgloss.Style {
	switch {
	case delay < 0:
		return stErr
	case delay == 0:
		return stMuted
	case delay < 150:
		return stOK
	case delay < 400:
		return stWarn
	default:
		return stErr
	}
}
