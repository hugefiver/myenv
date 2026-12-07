package ui

import tea "charm.land/bubbletea/v2"

func (m *groupsModel) Update(msg tea.Msg) (tea.Cmd, string, bool) {
	switch result := msg.(type) {
	case groupsLoadedMsg:
		return m.handleGroupsLoaded(result)
	case selectedMsg:
		return m.handleSelected(result)
	case unfixedMsg:
		return m.handleUnfixed(result)
	case groupDelayMsg:
		return m.handleGroupDelay(result)
	case groupNodeDelayMsg:
		target := result.Target
		if target == "" {
			target = groupNodeDelayTarget(result.Group, result.Node)
		}
		if !m.delayRequests.IsCurrent(result.RequestID, target) {
			return nil, "", false
		}
		if result.Err != nil {
			m.delay[result.Node] = -1
			return nil, "node test: " + result.Err.Error(), true
		}
		m.delay[result.Node] = result.Delay
		return nil, "node tested", false
	case tea.PasteMsg:
		if m.searching {
			m.search += result.Content
			m.normalizeCursors()
		}
		return nil, "", false
	case tea.MouseWheelMsg:
		return m.handleMouseWheel(result)
	case tea.MouseClickMsg:
		return m.handleMouseClick(result)
	case tea.KeyPressMsg:
		return m.handleKey(result)
	}
	return nil, "", false
}

func (m *groupsModel) paneAtX(x int) pane {
	if m.width < 46 {
		return m.focus
	}
	lw := m.leftPaneWidth()
	// Outer frame border + padding takes 2 columns on the left.
	if x < lw+2 {
		return paneLeft
	}
	return paneRight
}

func (m *groupsModel) handleMouseWheel(ev tea.MouseWheelMsg) (tea.Cmd, string, bool) {
	target := m.paneAtX(ev.X)
	if target == paneLeft {
		rows := m.visibleRows()
		prev := m.leftCursor
		switch ev.Button {
		case tea.MouseWheelUp:
			if m.leftCursor > 0 {
				m.leftCursor--
			}
		case tea.MouseWheelDown:
			if m.leftCursor+1 < len(rows) {
				m.leftCursor++
			}
		}
		if m.leftCursor != prev {
			m.rightCursor, m.rightScroll = 0, 0
		}
	} else {
		nodes := m.visibleNodes()
		switch ev.Button {
		case tea.MouseWheelUp:
			if m.rightCursor > 0 {
				m.rightCursor--
			}
		case tea.MouseWheelDown:
			if m.rightCursor+1 < len(nodes) {
				m.rightCursor++
			}
		}
	}
	m.normalizeCursors()
	return nil, "", false
}

func (m *groupsModel) handleMouseClick(ev tea.MouseClickMsg) (tea.Cmd, string, bool) {
	if ev.Button != tea.MouseLeft {
		return nil, "", false
	}
	paneBorder := 1
	if m.width < 46 {
		paneBorder = 0
	}
	target := m.paneAtX(ev.X)
	if target == paneLeft {
		rows := m.visibleRows()
		m.focus = paneLeft
		// tab=0, frame border=1, header=2, optional pane border, rows start at y=3+paneBorder.
		idx := m.leftScroll + (ev.Y - (3 + paneBorder))
		if idx >= 0 && idx < len(rows) {
			if idx != m.leftCursor {
				m.rightCursor, m.rightScroll = 0, 0
			}
			m.leftCursor = idx
			m.normalizeCursors()
		}
		return nil, "", false
	}
	nodes := m.visibleNodes()
	if len(nodes) == 0 {
		return nil, "", false
	}
	m.focus = paneRight
	// tab=0, frame border=1, header=2, optional pane border, right title, blank, nodes start at y=5+paneBorder.
	idx := m.rightScroll + (ev.Y - (5 + paneBorder))
	if idx >= 0 && idx < len(nodes) {
		m.rightCursor = idx
		m.normalizeCursors()
	}
	return nil, "", false
}

func (m *groupsModel) handleKey(key tea.KeyPressMsg) (tea.Cmd, string, bool) {
	m.normalizeCursors()
	if m.searching {
		return m.handleSearchKey(key)
	}
	switch key.String() {
	case "tab", "h", "l", "left", "right":
		if len(m.visibleRows()) == 0 || len(m.visibleNodes()) == 0 {
			return nil, "", false
		}
		if m.focus == paneLeft {
			m.focus = paneRight
		} else {
			m.focus = paneLeft
		}
		return nil, "", false
	case "esc":
		if m.search != "" {
			m.search = ""
			m.normalizeCursors()
			return nil, "search cleared", false
		}
		return nil, "", false
	case "/":
		m.searching = true
		m.search = ""
		return nil, "search:", false
	case "s":
		m.sortByDelay = !m.sortByDelay
		m.normalizeCursors()
		if m.sortByDelay {
			return nil, "nodes sorted by delay", false
		}
		return nil, "nodes in original order", false
	case "f":
		m.hideTimeout = !m.hideTimeout
		m.normalizeCursors()
		if m.hideTimeout {
			return nil, "hiding timed-out nodes", false
		}
		return nil, "showing all nodes", false
	case "g":
		m.showGlobal = !m.showGlobal
		m.normalizeCursors()
		return nil, "", false
	case "H":
		m.showHidden = !m.showHidden
		m.normalizeCursors()
		return nil, "", false
	case "r":
		return m.load(), "refreshing", false
	}
	if m.focus == paneLeft {
		return m.handleLeftKey(key)
	}
	return m.handleRightKey(key)
}

func (m *groupsModel) handleSearchKey(key tea.KeyPressMsg) (tea.Cmd, string, bool) {
	switch key.Code {
	case tea.KeyEsc:
		m.searching = false
		m.search = ""
	case tea.KeyEnter:
		m.searching = false
	case tea.KeyBackspace:
		m.search = removeLastRune(m.search)
	default:
		m.search = appendKeyRunes(m.search, key)
	}
	m.normalizeCursors()
	return nil, "", false
}

func (m *groupsModel) handleLeftKey(key tea.KeyPressMsg) (tea.Cmd, string, bool) {
	rows := m.visibleRows()
	if len(rows) == 0 {
		m.normalizeCursors()
		return nil, "", false
	}
	if !validIndex(m.leftCursor, len(rows)) {
		m.leftCursor = 0
	}
	prev := m.leftCursor
	switch key.String() {
	case "up", "k":
		if m.leftCursor > 0 {
			m.leftCursor--
		}
	case "down", "j":
		if m.leftCursor+1 < len(rows) {
			m.leftCursor++
		}
	case "home":
		m.leftCursor = 0
	case "end":
		m.leftCursor = len(rows) - 1
	case "enter":
		if len(m.visibleNodes()) == 0 {
			return nil, "", false
		}
		m.focus, m.rightCursor, m.rightScroll = paneRight, 0, 0
	case "t", "T":
		if len(m.visibleNodes()) == 0 {
			return nil, "", false
		}
		selectFastest := key.String() == "T"
		return m.testGroup(rows[m.leftCursor].name, selectFastest), groupTestStatus(selectFastest), false
	case "u":
		row := rows[m.leftCursor]
		if row.typ == "Selector" {
			return nil, "selector group cannot be unfixed", false
		}
		return m.unfixGroup(row.name), "unfixing " + row.name, false
	}
	if m.leftCursor != prev {
		m.rightCursor, m.rightScroll = 0, 0
	}
	return nil, "", false
}

func (m *groupsModel) handleRightKey(key tea.KeyPressMsg) (tea.Cmd, string, bool) {
	group := m.currentGroup()
	if group == nil {
		m.normalizeCursors()
		return nil, "", false
	}
	nodes := m.visibleNodes()
	if len(nodes) == 0 {
		m.normalizeCursors()
		return nil, "", false
	}
	if !validIndex(m.rightCursor, len(nodes)) {
		m.rightCursor = 0
	}
	switch key.String() {
	case "up", "k":
		if m.rightCursor > 0 {
			m.rightCursor--
		}
	case "down", "j":
		if m.rightCursor+1 < len(nodes) {
			m.rightCursor++
		}
	case "home":
		m.rightCursor = 0
	case "end":
		m.rightCursor = len(nodes) - 1
	case "enter":
		return m.selectNode(group.Name, nodes[m.rightCursor]), "selecting", false
	case "t", "d":
		return m.testNode(group.Name, nodes[m.rightCursor]), "testing node", false
	case "T":
		return m.testGroup(group.Name, true), groupTestStatus(true), false
	case "u":
		if group.Type == "Selector" {
			return nil, "selector group cannot be unfixed", false
		}
		return m.unfixGroup(group.Name), "unfixing " + group.Name, false
	}
	return nil, "", false
}

func groupTestStatus(selectFastest bool) string {
	if selectFastest {
		return "Auto: testing & selecting"
	}
	return "testing group"
}
