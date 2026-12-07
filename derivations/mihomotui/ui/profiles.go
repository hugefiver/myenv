package ui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"

	"mihomotui/api"
	"mihomotui/internal/termtext"
	"mihomotui/profiles"
)

type profileEditedMsg struct {
	name string
	err  error
}

type profileSubView uint8

const (
	profileSubList profileSubView = iota
	profileSubOverrides
	profileSubSettings
)

type profilesModel struct {
	ctx              context.Context
	cli              *api.Client
	store            *profiles.Store
	entries          []profiles.Entry
	overrides        []profiles.OverrideEntry
	globalSettings   *profiles.SettingsPatch
	activeID         string
	request          profileRequest
	requestNo        requestID
	busy             bool
	subView          profileSubView
	cursor           int
	scroll           int
	overrideCursor   int
	overrideScroll   int
	settingsCursor   int
	settingsScroll   int
	settingsGlobal   bool
	width            int
	height           int
	importing        bool
	renaming         bool
	renameID         string
	confirmDeleteID  string
	overrideInput    overrideInputMode
	overrideTargetID string
	confirmDelOvID   string
	editingSetting   bool
	previewOpen      bool
	previewProfile   string
	previewApplied   []string
	previewLogs      []string
	previewLines     []string
	previewErr       string
	previewScroll    int
	input            string
}

func newProfilesModel(ctx context.Context, cli *api.Client, store *profiles.Store) *profilesModel {
	model := &profilesModel{ctx: ctx, cli: cli, store: store, settingsGlobal: true}
	model.syncFromStore()
	return model
}

func (m *profilesModel) helpMode() string {
	if m.previewOpen {
		return "preview"
	}
	if m.importing {
		return "import"
	}
	if m.renaming || m.overrideInput != overrideInputNone {
		return "rename"
	}
	if m.editingSetting {
		return "setting-edit"
	}
	if m.confirmDeleteID != "" || m.confirmDelOvID != "" {
		return "confirm"
	}
	switch m.subView {
	case profileSubOverrides:
		return "overrides"
	case profileSubSettings:
		return "settings"
	}
	return ""
}

func (m *profilesModel) modalActive() bool {
	return m.importing || m.renaming || m.confirmDeleteID != "" ||
		m.overrideInput != overrideInputNone || m.confirmDelOvID != "" ||
		m.editingSetting || m.previewOpen
}

func (m *profilesModel) syncFromStore() {
	selected := ""
	if entry, ok := m.entryAt(m.cursor); ok {
		selected = entry.ID
	}
	selectedOv := ""
	if ov, ok := m.overrideAt(m.overrideCursor); ok {
		selectedOv = ov.ID
	}

	snapshot := m.store.Snapshot()
	m.entries = append(m.entries[:0], snapshot.Profiles...)
	sort.Slice(m.entries, func(i, j int) bool {
		if m.entries[i].CreatedAt.Equal(m.entries[j].CreatedAt) {
			return m.entries[i].ID < m.entries[j].ID
		}
		return m.entries[i].CreatedAt.Before(m.entries[j].CreatedAt)
	})
	m.activeID = snapshot.ActiveID
	m.overrides = append(m.overrides[:0], snapshot.Overrides...)
	m.globalSettings = snapshot.GlobalSettings.Clone()

	if selected != "" {
		matched := false
		for i := range m.entries {
			if m.entries[i].ID == selected {
				m.cursor = i
				matched = true
				break
			}
		}
		if !matched {
			m.cursor = normalizedCursor(m.cursor, len(m.entries))
		}
	} else {
		m.cursor = normalizedCursor(m.cursor, len(m.entries))
	}

	if selectedOv != "" {
		matched := false
		for i := range m.overrides {
			if m.overrides[i].ID == selectedOv {
				m.overrideCursor = i
				matched = true
				break
			}
		}
		if !matched {
			m.overrideCursor = normalizedCursor(m.overrideCursor, len(m.overrides))
		}
	} else {
		m.overrideCursor = normalizedCursor(m.overrideCursor, len(m.overrides))
	}
}

func normalizedCursor(cursor, length int) int {
	if length == 0 || cursor < 0 {
		return 0
	}
	if cursor >= length {
		return length - 1
	}
	return cursor
}

func (m *profilesModel) entryAt(index int) (profiles.Entry, bool) {
	if index < 0 || index >= len(m.entries) {
		return profiles.Entry{}, false
	}
	return m.entries[index], true
}

func (m *profilesModel) load() tea.Cmd {
	m.syncFromStore()
	return nil
}

func (m *profilesModel) Update(msg tea.Msg) (tea.Cmd, string, bool) {
	switch value := msg.(type) {
	case profileResultMsg:
		return m.handleProfileResult(value)
	case profileEditedMsg:
		m.syncFromStore()
		if value.err != nil {
			return nil, fmt.Sprintf("editor failed: %v", value.err), true
		}
		return nil, fmt.Sprintf("edited %s (press enter to apply)", value.name), false
	case overrideEditedMsg:
		m.syncFromStore()
		if value.err != nil {
			return nil, fmt.Sprintf("editor failed: %v", value.err), true
		}
		return nil, fmt.Sprintf("edited override %s (press v to preview or A to apply)", value.name), false
	case tea.PasteMsg:
		if m.importing || m.renaming || m.overrideInput != overrideInputNone || m.editingSetting {
			m.input += value.Content
		}
		return nil, "", false
	case tea.MouseWheelMsg:
		return m.handleMouseWheel(value)
	case tea.MouseClickMsg:
		return m.handleMouseClick(value)
	case tea.KeyPressMsg:
		return m.handleKey(value)
	}
	return nil, "", false
}

func (m *profilesModel) handleMouseWheel(ev tea.MouseWheelMsg) (tea.Cmd, string, bool) {
	if m.previewOpen {
		maxScroll := len(m.previewLines) - m.previewViewHeight()
		if maxScroll < 0 {
			maxScroll = 0
		}
		switch ev.Button {
		case tea.MouseWheelUp:
			if m.previewScroll > 0 {
				m.previewScroll--
			}
		case tea.MouseWheelDown:
			if m.previewScroll < maxScroll {
				m.previewScroll++
			}
		}
		return nil, "", false
	}
	if m.modalActive() {
		return nil, "", false
	}
	delta := 0
	switch ev.Button {
	case tea.MouseWheelUp:
		delta = -1
	case tea.MouseWheelDown:
		delta = 1
	default:
		return nil, "", false
	}
	switch m.subView {
	case profileSubOverrides:
		m.overrideCursor = normalizedCursor(m.overrideCursor+delta, len(m.overrides))
	case profileSubSettings:
		m.settingsCursor = normalizedCursor(m.settingsCursor+delta, len(settingFields))
	default:
		m.cursor = normalizedCursor(m.cursor+delta, len(m.entries))
	}
	return nil, "", false
}

func (m *profilesModel) handleMouseClick(ev tea.MouseClickMsg) (tea.Cmd, string, bool) {
	if m.modalActive() || ev.Button != tea.MouseLeft {
		return nil, "", false
	}
	switch m.subView {
	case profileSubOverrides:
		// tab=0, border=1, subheader=2, info=3, blank=4, rows start at y=5
		idx := m.overrideScroll + (ev.Y - 5)
		if idx >= 0 && idx < len(m.overrides) {
			m.overrideCursor = idx
		}
	case profileSubSettings:
		// tab=0, border=1, subheader=2, scope=3, blank=4, rows start at y=5
		idx := m.settingsScroll + (ev.Y - 5)
		if idx >= 0 && idx < len(settingFields) {
			m.settingsCursor = idx
		}
	default:
		// tab=0, border=1, subheader=2, blank=3, rows start at y=4
		idx := m.scroll + (ev.Y - 4)
		if idx >= 0 && idx < len(m.entries) {
			m.cursor = idx
		}
	}
	return nil, "", false
}

func (m *profilesModel) handleKey(key tea.KeyPressMsg) (tea.Cmd, string, bool) {
	if m.previewOpen {
		return m.handlePreviewKey(key)
	}
	if m.importing {
		return m.handleImportKey(key)
	}
	if m.renaming {
		return m.handleRenameKey(key)
	}
	if m.confirmDeleteID != "" {
		return m.handleConfirmDeleteKey(key)
	}
	switch m.subView {
	case profileSubOverrides:
		return m.handleOverridesKey(key)
	case profileSubSettings:
		return m.handleSettingsKey(key)
	}

	switch key.Code {
	case tea.KeyTab:
		m.subView = profileSubOverrides
		return nil, "", false
	case tea.KeyUp:
		m.cursor = normalizedCursor(m.cursor-1, len(m.entries))
	case tea.KeyDown:
		m.cursor = normalizedCursor(m.cursor+1, len(m.entries))
	case tea.KeyHome:
		m.cursor = 0
	case tea.KeyEnd:
		m.cursor = normalizedCursor(len(m.entries)-1, len(m.entries))
	case tea.KeyEnter:
		return m.applyProfile(m.cursor)
	default:
		switch key.Text {
		case "k":
			m.cursor = normalizedCursor(m.cursor-1, len(m.entries))
		case "j":
			m.cursor = normalizedCursor(m.cursor+1, len(m.entries))
		case "i":
			m.importing = true
			m.input = ""
			return nil, "import: enter file path or URL", false
		case "r":
			if entry, ok := m.entryAt(m.cursor); ok {
				m.renaming = true
				m.renameID = entry.ID
				m.input = entry.Name
				return nil, "rename: enter new name", false
			}
		case "e":
			return m.editProfile(m.cursor)
		case "d":
			if entry, ok := m.entryAt(m.cursor); ok {
				m.confirmDeleteID = entry.ID
				return nil, fmt.Sprintf("confirm delete %s? (y/d confirm, esc cancel)", termtext.SingleLine(entry.Name)), false
			}
		case "R":
			return m.refreshURL(m.cursor)
		case "o":
			m.subView = profileSubOverrides
		case "s":
			m.subView = profileSubSettings
			if _, ok := m.entryAt(m.cursor); ok {
				m.settingsGlobal = false
			} else {
				m.settingsGlobal = true
			}
		case "S":
			m.subView = profileSubSettings
			m.settingsGlobal = true
		case "v":
			return m.openPreview()
		}
	}
	return nil, "", false
}

func (m *profilesModel) handleConfirmDeleteKey(key tea.KeyPressMsg) (tea.Cmd, string, bool) {
	targetID := m.confirmDeleteID
	m.confirmDeleteID = ""
	if key.Code == tea.KeyEsc {
		return nil, "delete canceled", false
	}
	switch key.Text {
	case "y", "Y", "d":
		for i, entry := range m.entries {
			if entry.ID == targetID {
				return m.deleteProfile(i)
			}
		}
	}
	return nil, "delete canceled", false
}

func (m *profilesModel) handleRenameKey(key tea.KeyPressMsg) (tea.Cmd, string, bool) {
	switch key.Code {
	case tea.KeyEsc:
		m.renaming = false
		m.renameID = ""
		m.input = ""
		return nil, "", false
	case tea.KeyEnter:
		name, err := normalizeSingleInput(m.input)
		if err != nil {
			return nil, "profile name is invalid", true
		}
		cmd, status, isErr := m.renameProfile(m.renameID, name)
		if cmd != nil {
			m.renaming = false
			m.renameID = ""
			m.input = ""
		}
		return cmd, status, isErr
	case tea.KeyBackspace:
		m.input = removeLastRune(m.input)
	default:
		m.input = appendKeyRunes(m.input, key)
	}
	return nil, "", false
}

func (m *profilesModel) handleImportKey(key tea.KeyPressMsg) (tea.Cmd, string, bool) {
	switch key.Code {
	case tea.KeyEsc:
		m.importing = false
		m.input = ""
		return nil, "", false
	case tea.KeyEnter:
		input, err := normalizeSingleInput(m.input)
		if err != nil {
			return nil, err.Error(), true
		}
		cmd, status, isErr := m.importEntry(input)
		if cmd != nil {
			m.importing = false
			m.input = ""
		}
		return cmd, status, isErr
	case tea.KeyBackspace:
		m.input = removeLastRune(m.input)
	default:
		m.input = appendKeyRunes(m.input, key)
	}
	return nil, "", false
}

func (m *profilesModel) editProfile(index int) (tea.Cmd, string, bool) {
	entry, ok := m.entryAt(index)
	if !ok {
		return nil, "", false
	}
	path, err := m.store.Path(entry.ID)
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
	name := entry.Name
	return tea.ExecProcess(c, func(err error) tea.Msg {
		return profileEditedMsg{name: name, err: err}
	}), "opening editor for " + termtext.SingleLine(name), false
}

func (m *profilesModel) renderSubHeader() string {
	pStyle, oStyle, sStyle := stMuted, stMuted, stMuted
	switch m.subView {
	case profileSubOverrides:
		oStyle = stTitle
	case profileSubSettings:
		sStyle = stTitle
	default:
		pStyle = stTitle
	}
	parts := []textSegment{
		segment(pStyle, fmt.Sprintf("Profiles (%d)", len(m.entries))),
		segment(stMuted, "  |  "),
		segment(oStyle, fmt.Sprintf("Overrides (%d)", len(m.overrides))),
		segment(stMuted, "  |  "),
		segment(sStyle, fmt.Sprintf("Settings (G:%d)", countSettingsFields(m.globalSettings))),
	}
	if m.confirmDeleteID != "" {
		parts = append(parts, segment(stErr, "  CONFIRM DELETE (y/d confirm, esc cancel)"))
	}
	return renderTextLine(m.width, parts...)
}

func (m *profilesModel) overrideSummaryFor(entry profiles.Entry) string {
	globalCount := 0
	for _, ov := range m.overrides {
		if ov.Enabled && ov.Global {
			globalCount++
		}
	}
	localCount := 0
	byID := make(map[string]profiles.OverrideEntry, len(m.overrides))
	for _, ov := range m.overrides {
		byID[ov.ID] = ov
	}
	for _, ref := range entry.Overrides {
		if ov, ok := byID[ref]; ok && ov.Enabled && !ov.Global {
			localCount++
		}
	}
	gSet := countSettingsFields(m.globalSettings)
	pSet := countSettingsFields(entry.Settings)
	if globalCount == 0 && localCount == 0 && gSet == 0 && pSet == 0 {
		return ""
	}
	return fmt.Sprintf("overrides: %d global + %d local  |  settings: global(%d) profile(%d)", globalCount, localCount, gSet, pSet)
}

func (m *profilesModel) View() string {
	if m.previewOpen {
		return m.renderPreviewView()
	}
	if m.subView == profileSubOverrides {
		return m.renderOverridesView()
	}
	if m.subView == profileSubSettings {
		return m.renderSettingsView()
	}

	var output strings.Builder
	output.WriteString(m.renderSubHeader() + "\n\n")
	if m.importing {
		output.WriteString(renderTextLine(m.width,
			segment(stMuted, "Import: "),
			segment(stBase, termtext.Truncate(m.input, m.width)),
			segment(stPlain, "\u2588"),
		) + "\n\n")
		output.WriteString(renderTextLine(m.width, segment(stMuted, "enter confirm  esc cancel")) + "\n")
		return output.String()
	}
	if m.renaming {
		output.WriteString(renderTextLine(m.width,
			segment(stMuted, "Rename: "),
			segment(stBase, termtext.Truncate(m.input, m.width)),
			segment(stPlain, "\u2588"),
		) + "\n\n")
		output.WriteString(renderTextLine(m.width, segment(stMuted, "enter save  esc cancel")) + "\n")
		return output.String()
	}
	if len(m.entries) == 0 {
		output.WriteString(renderTextLine(m.width, segment(stMuted, "no profiles imported")) + "\n\n")
		output.WriteString(renderTextLine(m.width, segment(stMuted, "[i] import from file or URL  [o] overrides  [S] global settings")))
		return output.String()
	}

	var detailLines []string
	if entry, ok := m.entryAt(m.cursor); ok {
		detailLines = append(detailLines, renderTextLine(m.width, segment(stMuted, "file: "), segment(stBase, entry.File)))
		if entry.Kind == profiles.KindURL {
			detailLines = append(detailLines, renderTextLine(m.width, segment(stMuted, "url:  "), segment(stBase, entry.URL)))
		}
		if entry.Subscription != nil {
			sub := &api.SubscriptionInfo{
				Upload:   entry.Subscription.Upload,
				Download: entry.Subscription.Download,
				Total:    entry.Subscription.Total,
				Expire:   entry.Subscription.Expire,
			}
			if summary := formatSubscriptionSummary(sub); summary != "" {
				detailLines = append(detailLines, renderTextLine(m.width, segment(stMuted, "sub:  "), segment(stCyan, summary)))
			}
		}
		if ovSummary := m.overrideSummaryFor(entry); ovSummary != "" {
			detailLines = append(detailLines, renderTextLine(m.width, segment(stMuted, "hook: "), segment(stOK, ovSummary)))
		}
		detailLines = append(detailLines, renderTextLine(m.width, segment(stMuted, "time: "), segment(stMuted, entry.UpdatedAt.Format("2006-01-02 15:04:05"))))
	}

	reservedLines := 2
	if len(detailLines) > 0 {
		reservedLines += 1 + len(detailLines)
	}
	listHeight := m.height - reservedLines
	if listHeight < 1 {
		listHeight = 1
	}
	m.scroll = clampScroll(m.cursor, m.scroll, listHeight, len(m.entries))
	end := m.scroll + listHeight
	if end > len(m.entries) {
		end = len(m.entries)
	}
	nameWidth := m.width - 24
	if nameWidth < 10 {
		nameWidth = 10
	}
	for i := m.scroll; i < end; i++ {
		entry := m.entries[i]
		selected := i == m.cursor
		cursor := "  "
		cursorStyle := stPlain
		nameStyle := stPlain
		dateStyle := stMuted
		if selected {
			cursor, cursorStyle = "\u25b8 ", stSelMark
			nameStyle = stSelName
			dateStyle = stBase
		}
		active, activeStyle := " ", stPlain
		if entry.ID == m.activeID {
			active, activeStyle = "●", stMark
		}
		name := termtext.PadRight(entry.Name, nameWidth)
		parts := []textSegment{
			segment(cursorStyle, cursor),
			segment(activeStyle, active),
			segment(stPlain, " "),
			segment(stCyan, strings.ToUpper(string(entry.Kind))),
			segment(stPlain, " "),
			segment(nameStyle, name),
			segment(stPlain, " "),
			segment(dateStyle, entry.UpdatedAt.Format("2006-01-02")),
		}
		if i > m.scroll {
			output.WriteByte('\n')
		}
		if selected {
			output.WriteString(renderHighlightedLine(m.width, colSelBg, parts...))
		} else {
			output.WriteString(renderTextLine(m.width, parts...))
		}
	}

	if len(detailLines) > 0 {
		output.WriteString("\n\n")
		output.WriteString(strings.Join(detailLines, "\n"))
	}
	return output.String()
}
