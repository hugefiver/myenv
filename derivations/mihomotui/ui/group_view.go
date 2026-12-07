package ui

import (
	"strings"

	"charm.land/lipgloss/v2"

	"mihomotui/internal/termtext"
)

func (m *groupsModel) View() string {
	header := m.renderHeader()
	return header + "\n" + m.renderSplit(header)
}

func (m *groupsModel) renderHeader() string {
	mode := "?"
	tunOn := false
	if m.cfg != nil {
		mode = termtext.Truncate(strings.ToLower(termtext.SingleLine(m.cfg.Mode)), m.width)
		tunOn = m.cfg.Tun.Enable
	}
	modeStyle := stMuted
	switch mode {
	case "global":
		modeStyle = stWarn
	case "direct":
		modeStyle = stCyan
	case "rule":
		modeStyle = stOK
	}
	tunText, tunStyle := "off", stErr
	if tunOn {
		tunText, tunStyle = "on", stOK
	}
	parts := []textSegment{
		segment(stMuted, "mode: "), segment(modeStyle, mode),
		segment(stMuted, "   tun: "), segment(tunStyle, tunText),
		segment(stMuted, "   groups: "), segment(stBase, formatInt(len(m.visibleRows()))),
	}
	if m.searching || m.search != "" {
		tag := "/" + termtext.Truncate(m.search, m.width)
		if m.searching {
			tag += "_"
		}
		parts = append(parts, segment(stMark, "   "+tag))
	}
	if m.hideGlobal() {
		parts = append(parts, segment(stMuted, "   (GLOBAL hidden, g to show)"))
	}
	if !m.showHidden && m.hasHiddenGroups() {
		parts = append(parts, segment(stMuted, "   (hidden groups, H to show)"))
	}
	if m.sortByDelay {
		parts = append(parts, segment(stCyan, "   [sort:delay]"))
	}
	if m.hideTimeout {
		parts = append(parts, segment(stWarn, "   [hide:timeout]"))
	}
	return renderTextLine(m.width, parts...)
}

func (m *groupsModel) leftPaneWidth() int {
	leftWidth := m.width * 35 / 100
	if leftWidth < 24 {
		leftWidth = 24
	}
	if leftWidth > m.width-30 {
		leftWidth = m.width - 30
	}
	return leftWidth
}

func (m *groupsModel) renderSplit(header string) string {
	availableHeight := m.height - lipgloss.Height(header)
	if availableHeight < 1 {
		availableHeight = 1
	}
	width := m.width
	paneFrameW := stPane.GetHorizontalFrameSize()
	paneFrameH := stPane.GetVerticalFrameSize()
	if width < 46 || availableHeight < paneFrameH+1 {
		if m.focus == paneRight {
			return fitLines(m.renderRight(width, availableHeight), availableHeight)
		}
		return fitLines(m.renderLeft(width, availableHeight), availableHeight)
	}
	leftWidth := m.leftPaneWidth()
	rightWidth := width - leftWidth
	leftInnerW := leftWidth - paneFrameW
	if leftInnerW < 1 {
		leftInnerW = 1
	}
	rightInnerW := rightWidth - paneFrameW
	if rightInnerW < 1 {
		rightInnerW = 1
	}
	innerHeight := availableHeight - paneFrameH
	left := fitLines(m.renderLeft(leftInnerW, innerHeight), innerHeight)
	right := fitLines(m.renderRight(rightInnerW, innerHeight), innerHeight)
	leftStyle, rightStyle := stPane, stPane
	if m.focus == paneLeft {
		leftStyle = stPaneA
	} else {
		rightStyle = stPaneA
	}
	leftBox := leftStyle.Width(leftWidth).Height(availableHeight).MaxWidth(leftWidth).MaxHeight(availableHeight).Render(left)
	rightBox := rightStyle.Width(rightWidth).Height(availableHeight).MaxWidth(rightWidth).MaxHeight(availableHeight).Render(right)
	return lipgloss.JoinHorizontal(lipgloss.Top, leftBox, rightBox)
}

func (m *groupsModel) renderLeft(width, height int) string {
	rows := m.visibleRows()
	if len(rows) == 0 {
		m.leftCursor, m.leftScroll, m.rightCursor, m.rightScroll = 0, 0, 0, 0
		return renderTextLine(width, segment(stMuted, "no groups"))
	}
	if !validIndex(m.leftCursor, len(rows)) {
		m.leftCursor = 0
	}
	m.leftScroll = clampScroll(m.leftCursor, m.leftScroll, height, len(rows))
	end := m.leftScroll + height
	if end > len(rows) {
		end = len(rows)
	}
	lines := make([]string, 0, end-m.leftScroll)
	for index := m.leftScroll; index < end; index++ {
		row := rows[index]
		selected := index == m.leftCursor
		focused := selected && m.focus == paneLeft
		cursor := "  "
		cursorStyle := stPlain
		nameStyle := stPlain
		metaStyle := stMuted
		if focused {
			cursor, cursorStyle = "▸ ", stSelMark
			nameStyle = stSelName
			metaStyle = stBase
		} else if selected {
			cursor, cursorStyle = "▸ ", stSelMarkDim
			nameStyle = stSelNameDim
		}
		latency := ""
		latencyStyle := metaStyle
		if delay, ok := m.delay[row.name]; ok && delay > 0 {
			latency = "  " + itoaMs(delay)
			latencyStyle = delayStyle(delay)
		}
		typeText := "[" + termtext.Truncate(shortType(row.typ), width) + "] "
		rem := width - termtext.Width(cursor) - termtext.Width(typeText) -
			termtext.Width(" → ") - termtext.Width(latency)
		name := row.name
		now := row.now
		if rem > 0 {
			rawNameW := termtext.Width(row.name)
			rawNowW := termtext.Width(row.now)
			if rawNameW+rawNowW > rem {
				minName := rem / 2
				if minName < 8 && rem >= 12 {
					minName = 8
				}
				nameAlloc := min(rawNameW, max(minName, rem-rawNowW))
				nowAlloc := rem - nameAlloc
				name = termtext.Truncate(row.name, nameAlloc)
				now = termtext.Truncate(row.now, nowAlloc)
			}
		} else {
			name = termtext.Truncate(row.name, width)
			now = termtext.Truncate(row.now, width)
		}
		parts := []textSegment{
			segment(cursorStyle, cursor),
			segment(metaStyle, typeText),
			segment(nameStyle, name),
			segment(metaStyle, " → "),
			segment(stOK, now),
			segment(latencyStyle, latency),
		}
		if focused {
			lines = append(lines, renderHighlightedLine(width, colSelBg, parts...))
		} else if selected {
			lines = append(lines, renderHighlightedLine(width, colSelBgDim, parts...))
		} else {
			lines = append(lines, renderTextLine(width, parts...))
		}
	}
	return strings.Join(lines, "\n")
}

func (m *groupsModel) renderRight(width, height int) string {
	group := m.currentGroup()
	if group == nil {
		m.rightCursor, m.rightScroll = 0, 0
		return renderTextLine(width, segment(stMuted, "no group selected"))
	}
	nodes := m.visibleNodes()
	headerParts := []textSegment{
		segment(stTitle, group.Name),
		segment(stMuted, "  ["+termtext.Truncate(group.Type, width)+"]  current → "),
		segment(stOK, group.Now),
	}
	if group.Fixed != "" {
		headerParts = append(headerParts, segment(stWarn, "  (fixed, u unfix)"))
	}
	header := renderTextLine(width, headerParts...)
	bodyHeight := height - 2
	if bodyHeight < 1 {
		bodyHeight = 1
	}
	if len(nodes) == 0 {
		m.rightCursor, m.rightScroll = 0, 0
		return header + "\n\n" + renderTextLine(width, segment(stMuted, "no nodes"))
	}
	if !validIndex(m.rightCursor, len(nodes)) {
		m.rightCursor = 0
	}
	m.rightScroll = clampScroll(m.rightCursor, m.rightScroll, bodyHeight, len(nodes))
	end := m.rightScroll + bodyHeight
	if end > len(nodes) {
		end = len(nodes)
	}
	nameWidth := width - 28
	if nameWidth < 10 {
		nameWidth = 10
	}
	lines := make([]string, 0, 2+end-m.rightScroll)
	lines = append(lines, header, "")
	for index := m.rightScroll; index < end; index++ {
		node := nodes[index]
		selected := index == m.rightCursor
		focused := selected && m.focus == paneRight
		cursor := "  "
		cursorStyle := stPlain
		displayStyle := stPlain
		typeStyle := stMuted
		if focused {
			cursor, cursorStyle = "▸ ", stSelMark
			displayStyle = stSelName
			typeStyle = stBase
		} else if selected {
			cursor, cursorStyle = "▸ ", stSelMarkDim
			displayStyle = stSelNameDim
		}
		marker, markerStyle := "  ", stPlain
		if node == group.Now {
			marker, markerStyle = "● ", stOK
		}
		display := termtext.PadRight(node, nameWidth)
		proxyType := ""
		if proxy, ok := m.all[node]; ok {
			proxyType = proxy.Type
		}
		latency, latencyStyle := "", stPlain
		if delay, ok := m.delay[node]; ok {
			if delay <= 0 {
				latency, latencyStyle = "timeout", stErr
			} else {
				latency, latencyStyle = itoaMs(delay), delayStyle(delay)
			}
		}
		parts := []textSegment{
			segment(cursorStyle, cursor),
			segment(markerStyle, marker),
			segment(displayStyle, display),
			segment(stPlain, " "),
			segment(typeStyle, termtext.PadRight(proxyType, 12)),
			segment(stPlain, " "),
			segment(latencyStyle, latency),
		}
		if focused {
			lines = append(lines, renderHighlightedLine(width, colSelBg, parts...))
		} else if selected {
			lines = append(lines, renderHighlightedLine(width, colSelBgDim, parts...))
		} else {
			lines = append(lines, renderTextLine(width, parts...))
		}
	}
	return strings.Join(lines, "\n")
}

func itoaMs(delay int) string {
	if delay <= 0 {
		return "-"
	}
	return formatInt(delay) + "ms"
}

func formatInt(number int) string {
	if number == 0 {
		return "0"
	}
	negative := number < 0
	if negative {
		number = -number
	}
	var buffer [20]byte
	index := len(buffer)
	for number > 0 {
		index--
		buffer[index] = byte('0' + number%10)
		number /= 10
	}
	if negative {
		index--
		buffer[index] = '-'
	}
	return string(buffer[index:])
}
