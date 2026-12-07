package ui

import (
	"fmt"
	"strings"

	"mihomotui/internal/termtext"
)

type tab int

const (
	tabGroups tab = iota
	tabProxies
	tabConns
	tabRules
	tabLogs
	tabTraffic
	tabProfiles
	tabConfig
	tabCount
)

var tabNames = [...]string{
	"1 Groups",
	"2 Proxies",
	"3 Conns",
	"4 Rules",
	"5 Logs",
	"6 Traffic",
	"7 Profiles",
	"8 Config",
}

func tabAtX(x int) (tab, bool) {
	if x < 0 {
		return 0, false
	}
	pos := 0
	for i := tab(0); i < tabCount; i++ {
		w := termtext.Width(" " + tabNames[i] + " ")
		if x >= pos && x < pos+w {
			return i, true
		}
		pos += w
	}
	return 0, false
}

func renderTabs(active tab, width int, summary string) string {
	if width <= 0 {
		return ""
	}
	cells := make([]textSegment, 0, int(tabCount)+2)
	used := 0
	for i := tab(0); i < tabCount; i++ {
		s := stTabIdle
		if i == active {
			s = stTabActive
		}
		label := " " + tabNames[i] + " "
		used += termtext.Width(label)
		cells = append(cells, segment(s, label))
	}
	summary = termtext.SingleLine(summary)
	if summary != "" {
		summaryLabel := " " + summary + " "
		sumW := termtext.Width(summaryLabel)
		if gap := width - used - sumW; gap >= 2 {
			cells = append(cells, segment(stTabIdle, strings.Repeat(" ", gap)))
			cells = append(cells, segment(stTabSummary, summaryLabel))
		}
	}
	return stTabBar.Width(width).MaxWidth(width).MaxHeight(1).Render(renderTextLine(width, cells...))
}

func renderStatus(width int, status string, isErr bool) string {
	if width <= 0 {
		return ""
	}
	st := stStatus
	if isErr {
		st = st.Foreground(colErr)
	}
	if status == "" {
		status = " "
	}
	if width <= st.GetHorizontalFrameSize() {
		return st.Padding(0, 0).Width(width).MaxWidth(width).MaxHeight(1).Render(renderTextLine(width, segment(stPlain, status)))
	}
	contentWidth := width - st.GetHorizontalFrameSize()
	return st.Width(width).MaxWidth(width).MaxHeight(1).Render(renderTextLine(contentWidth, segment(stPlain, status)))
}

func renderHelp(width int, help string) string {
	if width <= 0 {
		return ""
	}
	return stHelp.Width(width).MaxWidth(width).MaxHeight(1).Render(renderTextLine(width, segment(stHelp, help)))
}

func humanBytes(n int64) string {
	const k = 1024.0
	f := float64(n)
	switch {
	case f < k:
		return fmt.Sprintf("%dB", n)
	case f < k*k:
		return fmt.Sprintf("%.1fK", f/k)
	case f < k*k*k:
		return fmt.Sprintf("%.1fM", f/(k*k))
	case f < k*k*k*k:
		return fmt.Sprintf("%.2fG", f/(k*k*k))
	default:
		return fmt.Sprintf("%.2fT", f/(k*k*k*k))
	}
}
