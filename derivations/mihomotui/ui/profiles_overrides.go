package ui

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	tea "charm.land/bubbletea/v2"

	"mihomotui/internal/termtext"
	"mihomotui/profiles"
)

type overrideEditedMsg struct {
	name string
	err  error
}

type overrideInputMode uint8

const (
	overrideInputNone overrideInputMode = iota
	overrideInputNewMerge
	overrideInputNewScript
	overrideInputImport
	overrideInputRename
)

func (m *profilesModel) overrideAt(index int) (profiles.OverrideEntry, bool) {
	if index < 0 || index >= len(m.overrides) {
		return profiles.OverrideEntry{}, false
	}
	return m.overrides[index], true
}

func (m *profilesModel) profileHasOverride(entry profiles.Entry, overrideID string) bool {
	for _, ref := range entry.Overrides {
		if ref == overrideID {
			return true
		}
	}
	return false
}

func (m *profilesModel) openPreview() (tea.Cmd, string, bool) {
	entry, ok := m.entryAt(m.cursor)
	if !ok {
		return nil, "no profile selected", true
	}
	res, err := m.store.ComposeWithReport(entry.ID)
	m.previewOpen = true
	m.previewProfile = entry.Name
	m.previewScroll = 0
	if err != nil {
		m.previewErr = termtext.SingleLine(err.Error())
		m.previewApplied = nil
		m.previewLogs = nil
		m.previewLines = nil
		return nil, "compose failed: " + m.previewErr, true
	}
	m.previewErr = ""
	m.previewApplied = res.Applied
	m.previewLogs = res.Logs
	m.previewLines = strings.Split(strings.TrimRight(string(res.Payload), "\n"), "\n")
	if len(res.Applied) == 0 {
		return nil, "preview: no overrides active (raw YAML)", false
	}
	return nil, fmt.Sprintf("preview: %d override(s) applied", len(res.Applied)), false
}

func (m *profilesModel) handlePreviewKey(key tea.KeyPressMsg) (tea.Cmd, string, bool) {
	maxScroll := len(m.previewLines) - m.previewViewHeight()
	if maxScroll < 0 {
		maxScroll = 0
	}
	switch key.Code {
	case tea.KeyEsc:
		m.previewOpen = false
		return nil, "", false
	case tea.KeyEnter:
		m.previewOpen = false
		return m.applyProfile(m.cursor)
	case tea.KeyUp:
		if m.previewScroll > 0 {
			m.previewScroll--
		}
	case tea.KeyDown:
		if m.previewScroll < maxScroll {
			m.previewScroll++
		}
	case tea.KeyPgUp:
		m.previewScroll -= m.previewViewHeight()
		if m.previewScroll < 0 {
			m.previewScroll = 0
		}
	case tea.KeyPgDown:
		m.previewScroll += m.previewViewHeight()
		if m.previewScroll > maxScroll {
			m.previewScroll = maxScroll
		}
	case tea.KeyHome:
		m.previewScroll = 0
	case tea.KeyEnd:
		m.previewScroll = maxScroll
	default:
		switch key.Text {
		case "v", "q":
			m.previewOpen = false
		case "k":
			if m.previewScroll > 0 {
				m.previewScroll--
			}
		case "j":
			if m.previewScroll < maxScroll {
				m.previewScroll++
			}
		}
	}
	return nil, "", false
}

func (m *profilesModel) previewViewHeight() int {
	headerLines := 3
	if len(m.previewLogs) > 0 {
		headerLines = 4
	}
	h := m.height - headerLines
	if h < 1 {
		h = 1
	}
	return h
}

func (m *profilesModel) renderPreviewView() string {
	var b strings.Builder
	b.WriteString(renderTextLine(m.width,
		segment(stTitle, "Preview: "+termtext.SingleLine(m.previewProfile)),
		segment(stMuted, "  (enter apply, esc close)"),
	) + "\n")
	if m.previewErr != "" {
		b.WriteString("\n")
		b.WriteString(renderTextLine(m.width, segment(stErr, "compose error: "+m.previewErr)) + "\n")
		return b.String()
	}
	pipeline := "raw (no overrides)"
	if len(m.previewApplied) > 0 {
		pipeline = strings.Join(m.previewApplied, " -> ")
	}
	b.WriteString(renderTextLine(m.width,
		segment(stMuted, "pipeline: "),
		segment(stCyan, pipeline),
	) + "\n")
	if len(m.previewLogs) > 0 {
		b.WriteString(renderTextLine(m.width,
			segment(stMuted, "script logs: "),
			segment(stWarn, strings.Join(m.previewLogs, " | ")),
		) + "\n")
	}
	b.WriteString("\n")

	view := m.previewViewHeight()
	if m.previewScroll > len(m.previewLines) {
		m.previewScroll = 0
	}
	end := m.previewScroll + view
	if end > len(m.previewLines) {
		end = len(m.previewLines)
	}
	for i := m.previewScroll; i < end; i++ {
		if i > m.previewScroll {
			b.WriteByte('\n')
		}
		lineNo := fmt.Sprintf("%4d ", i+1)
		b.WriteString(renderTextLine(m.width,
			segment(stMuted, lineNo),
			segment(stBase, m.previewLines[i]),
		))
	}
	return b.String()
}

func (m *profilesModel) handleOverridesKey(key tea.KeyPressMsg) (tea.Cmd, string, bool) {
	if m.overrideInput != overrideInputNone {
		return m.handleOverrideInputKey(key)
	}
	if m.confirmDelOvID != "" {
		return m.handleConfirmDeleteOverrideKey(key)
	}
	switch key.Code {
	case tea.KeyTab:
		m.subView = profileSubSettings
		return nil, "", false
	case tea.KeyEsc:
		m.subView = profileSubList
		return nil, "", false
	case tea.KeyUp:
		m.overrideCursor = normalizedCursor(m.overrideCursor-1, len(m.overrides))
	case tea.KeyDown:
		m.overrideCursor = normalizedCursor(m.overrideCursor+1, len(m.overrides))
	case tea.KeyHome:
		m.overrideCursor = 0
	case tea.KeyEnd:
		m.overrideCursor = normalizedCursor(len(m.overrides)-1, len(m.overrides))
	case tea.KeyEnter, tea.KeySpace:
		ov, ok := m.overrideAt(m.overrideCursor)
		if !ok {
			return nil, "", false
		}
		updated, err := m.store.ToggleOverrideEnabled(m.ctx, ov.ID)
		if err != nil {
			return nil, "toggle failed: " + err.Error(), true
		}
		m.syncFromStore()
		return nil, fmt.Sprintf("%s enabled=%s", termtext.SingleLine(updated.Name), boolStr(updated.Enabled)), false
	default:
		switch key.Text {
		case "k":
			m.overrideCursor = normalizedCursor(m.overrideCursor-1, len(m.overrides))
		case "j":
			m.overrideCursor = normalizedCursor(m.overrideCursor+1, len(m.overrides))
		case "n":
			m.overrideInput = overrideInputNewMerge
			m.input = ""
			return nil, "new merge override: enter name", false
		case "N":
			m.overrideInput = overrideInputNewScript
			m.input = ""
			return nil, "new JS script override: enter name", false
		case "i":
			m.overrideInput = overrideInputImport
			m.input = ""
			return nil, "import override: enter .yaml or .js path", false
		case "g":
			ov, ok := m.overrideAt(m.overrideCursor)
			if !ok {
				return nil, "", false
			}
			updated, err := m.store.ToggleOverrideGlobal(m.ctx, ov.ID)
			if err != nil {
				return nil, "scope toggle failed: " + err.Error(), true
			}
			m.syncFromStore()
			scope := "local"
			if updated.Global {
				scope = "global"
			}
			return nil, fmt.Sprintf("%s scope=%s", termtext.SingleLine(updated.Name), scope), false
		case "b":
			ov, ok := m.overrideAt(m.overrideCursor)
			if !ok {
				return nil, "", false
			}
			entry, pOK := m.entryAt(m.cursor)
			if !pOK {
				return nil, "no profile selected to bind", true
			}
			attached, err := m.store.ToggleProfileOverride(m.ctx, entry.ID, ov.ID)
			if err != nil {
				return nil, "bind failed: " + err.Error(), true
			}
			m.syncFromStore()
			verb := "detached from"
			if attached {
				verb = "attached to"
			}
			return nil, fmt.Sprintf("%s %s %s", termtext.SingleLine(ov.Name), verb, termtext.SingleLine(entry.Name)), false
		case "K", "[":
			ov, ok := m.overrideAt(m.overrideCursor)
			if !ok {
				return nil, "", false
			}
			nextPos, err := m.store.MoveOverride(m.ctx, ov.ID, -1)
			if err != nil {
				return nil, "reorder failed: " + err.Error(), true
			}
			m.syncFromStore()
			if nextPos >= 0 {
				m.overrideCursor = nextPos
			}
		case "J", "]":
			ov, ok := m.overrideAt(m.overrideCursor)
			if !ok {
				return nil, "", false
			}
			nextPos, err := m.store.MoveOverride(m.ctx, ov.ID, 1)
			if err != nil {
				return nil, "reorder failed: " + err.Error(), true
			}
			m.syncFromStore()
			if nextPos >= 0 {
				m.overrideCursor = nextPos
			}
		case "e":
			return m.editOverride(m.overrideCursor)
		case "r":
			if ov, ok := m.overrideAt(m.overrideCursor); ok {
				m.overrideInput = overrideInputRename
				m.overrideTargetID = ov.ID
				m.input = ov.Name
				return nil, "rename override: enter new name", false
			}
		case "d":
			if ov, ok := m.overrideAt(m.overrideCursor); ok {
				m.confirmDelOvID = ov.ID
				return nil, fmt.Sprintf("confirm delete override %s? (y/d confirm, esc cancel)", termtext.SingleLine(ov.Name)), false
			}
		case "v":
			return m.openPreview()
		case "A":
			return m.applyProfile(m.cursor)
		}
	}
	return nil, "", false
}

func (m *profilesModel) handleConfirmDeleteOverrideKey(key tea.KeyPressMsg) (tea.Cmd, string, bool) {
	targetID := m.confirmDelOvID
	m.confirmDelOvID = ""
	if key.Code == tea.KeyEsc {
		return nil, "delete canceled", false
	}
	switch key.Text {
	case "y", "Y", "d":
		if err := m.store.DeleteOverride(m.ctx, targetID); err != nil {
			return nil, "delete override failed: " + err.Error(), true
		}
		m.syncFromStore()
		return nil, "override deleted", false
	}
	return nil, "delete canceled", false
}

func (m *profilesModel) handleOverrideInputKey(key tea.KeyPressMsg) (tea.Cmd, string, bool) {
	switch key.Code {
	case tea.KeyEsc:
		m.overrideInput = overrideInputNone
		m.overrideTargetID = ""
		m.input = ""
		return nil, "", false
	case tea.KeyEnter:
		val, err := normalizeSingleInput(m.input)
		if err != nil {
			return nil, "input is invalid", true
		}
		mode := m.overrideInput
		targetID := m.overrideTargetID
		m.overrideInput = overrideInputNone
		m.overrideTargetID = ""
		m.input = ""
		switch mode {
		case overrideInputNewMerge:
			ov, err := m.store.CreateOverride(m.ctx, val, profiles.OverrideMerge, true, nil)
			if err != nil {
				return nil, "create merge failed: " + err.Error(), true
			}
			m.syncFromStore()
			m.overrideCursor = len(m.overrides) - 1
			return nil, "created merge: " + termtext.SingleLine(ov.Name) + " (press e to edit)", false
		case overrideInputNewScript:
			ov, err := m.store.CreateOverride(m.ctx, val, profiles.OverrideScript, true, nil)
			if err != nil {
				return nil, "create script failed: " + err.Error(), true
			}
			m.syncFromStore()
			m.overrideCursor = len(m.overrides) - 1
			return nil, "created script: " + termtext.SingleLine(ov.Name) + " (press e to edit)", false
		case overrideInputImport:
			ov, err := m.store.ImportOverrideFile(m.ctx, val, "", true)
			if err != nil {
				return nil, "import override failed: " + err.Error(), true
			}
			m.syncFromStore()
			m.overrideCursor = len(m.overrides) - 1
			return nil, "imported override: " + termtext.SingleLine(ov.Name), false
		case overrideInputRename:
			ov, err := m.store.RenameOverride(m.ctx, targetID, val)
			if err != nil {
				return nil, "rename override failed: " + err.Error(), true
			}
			m.syncFromStore()
			return nil, "renamed override: " + termtext.SingleLine(ov.Name), false
		}
	case tea.KeyBackspace:
		m.input = removeLastRune(m.input)
	default:
		m.input = appendKeyRunes(m.input, key)
	}
	return nil, "", false
}

func (m *profilesModel) editOverride(index int) (tea.Cmd, string, bool) {
	ov, ok := m.overrideAt(index)
	if !ok {
		return nil, "", false
	}
	path, err := m.store.OverridePath(ov.ID)
	if err != nil {
		return nil, err.Error(), true
	}
	editor := strings.TrimSpace(os.Getenv("VISUAL"))
	if editor == "" {
		editor = strings.TrimSpace(os.Getenv("EDITOR"))
	}
	if editor == "" {
		editor = "vi"
	}
	parts := strings.Fields(editor)
	if len(parts) == 0 {
		parts = []string{"vi"}
	}
	args := append(parts[1:], path)
	c := exec.Command(parts[0], args...)
	name := ov.Name
	return tea.ExecProcess(c, func(err error) tea.Msg {
		return overrideEditedMsg{name: name, err: err}
	}), "opening editor for " + termtext.SingleLine(name), false
}

func (m *profilesModel) renderOverridesView() string {
	var b strings.Builder
	headerLines := 2
	b.WriteString(m.renderSubHeader() + "\n")
	if m.confirmDelOvID != "" {
		b.WriteString(renderTextLine(m.width, segment(stErr, "CONFIRM DELETE OVERRIDE (y/d confirm, esc cancel)")) + "\n")
		headerLines = 3
	} else if entry, ok := m.entryAt(m.cursor); ok {
		b.WriteString(renderTextLine(m.width,
			segment(stMuted, "Target profile: "),
			segment(stCyan, termtext.SingleLine(entry.Name)),
			segment(stMuted, "   (b bind/unbind, space enable, g global/local, e edit)"),
		) + "\n")
		headerLines = 3
	}
	b.WriteString("\n")

	if m.overrideInput != overrideInputNone {
		prompt := "Override: "
		switch m.overrideInput {
		case overrideInputNewMerge:
			prompt = "New Merge YAML name: "
		case overrideInputNewScript:
			prompt = "New JS Script name: "
		case overrideInputImport:
			prompt = "Import (.yaml/.js) path: "
		case overrideInputRename:
			prompt = "Rename override: "
		}
		b.WriteString(renderTextLine(m.width,
			segment(stMuted, prompt),
			segment(stBase, termtext.Truncate(m.input, m.width)),
			segment(stMark, "\u2588"),
		) + "\n\n")
		b.WriteString(renderTextLine(m.width, segment(stMuted, "enter confirm  esc cancel")))
		return b.String()
	}

	if len(m.overrides) == 0 {
		b.WriteString(renderTextLine(m.width, segment(stMuted, "no overrides created")) + "\n\n")
		b.WriteString(renderTextLine(m.width, segment(stMuted, "[n] new merge YAML  [N] new JS script  [i] import file")))
		return b.String()
	}

	view := m.height - headerLines
	if view < 1 {
		view = 1
	}
	m.overrideScroll = clampScroll(m.overrideCursor, m.overrideScroll, view, len(m.overrides))
	end := m.overrideScroll + view
	if end > len(m.overrides) {
		end = len(m.overrides)
	}
	selectedProfile, hasProfile := m.entryAt(m.cursor)

	for i := m.overrideScroll; i < end; i++ {
		ov := m.overrides[i]
		selected := i == m.overrideCursor
		cur, curStyle, nameStyle := "  ", stPlain, stPlain
		metaStyle := stMuted
		if selected {
			cur, curStyle = "\u25b8 ", stSelMark
			nameStyle = stSelName
			metaStyle = stBase
		}
		enabledMark, enabledStyle := "[ ] ", metaStyle
		if ov.Enabled {
			enabledMark, enabledStyle = "[✓] ", stOK
		}
		kindBadge, kindStyle := "MERGE ", stCyan
		if ov.Kind == profiles.OverrideScript {
			kindBadge, kindStyle = "SCRIPT", stWarn
		}
		scopeBadge, scopeStyle := "LOCAL ", metaStyle
		if ov.Global {
			scopeBadge, scopeStyle = "GLOBAL", stOK
		}
		bindTag := ""
		if hasProfile && m.profileHasOverride(selectedProfile, ov.ID) {
			bindTag = "  +bound"
		}
		parts := []textSegment{
			segment(curStyle, cur),
			segment(enabledStyle, enabledMark),
			segment(kindStyle, kindBadge+" "),
			segment(scopeStyle, scopeBadge+" "),
			segment(nameStyle, termtext.PadRight(ov.Name, 26)),
			segment(stCyan, bindTag),
			segment(metaStyle, "  "+ov.File),
		}
		if i > m.overrideScroll {
			b.WriteByte('\n')
		}
		if selected {
			b.WriteString(renderHighlightedLine(m.width, colSelBg, parts...))
		} else {
			b.WriteString(renderTextLine(m.width, parts...))
		}
	}
	return b.String()
}
