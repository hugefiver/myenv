package ui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"mihomotui/api"
	"mihomotui/internal/termtext"
	"mihomotui/profiles"
)

type profileEditedMsg struct {
	name string
	err  error
}

type profilesModel struct {
	ctx             context.Context
	cli             *api.Client
	store           *profiles.Store
	entries         []profiles.Entry
	activeID        string
	request         profileRequest
	requestNo       requestID
	busy            bool
	cursor          int
	scroll          int
	width           int
	height          int
	importing       bool
	renaming        bool
	renameID        string
	confirmDeleteID string
	input           string
}

func newProfilesModel(ctx context.Context, cli *api.Client, store *profiles.Store) *profilesModel {
	model := &profilesModel{ctx: ctx, cli: cli, store: store}
	model.syncFromStore()
	return model
}

func (m *profilesModel) helpMode() string {
	if m.importing {
		return "import"
	}
	if m.renaming {
		return "rename"
	}
	if m.confirmDeleteID != "" {
		return "confirm"
	}
	return ""
}

func (m *profilesModel) modalActive() bool {
	return m.importing || m.renaming || m.confirmDeleteID != ""
}

func (m *profilesModel) syncFromStore() {
	selected := ""
	if entry, ok := m.entryAt(m.cursor); ok {
		selected = entry.ID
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
	if selected != "" {
		for i := range m.entries {
			if m.entries[i].ID == selected {
				m.cursor = i
				return
			}
		}
	}
	m.cursor = normalizedCursor(m.cursor, len(m.entries))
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
	case tea.PasteMsg:
		if m.importing || m.renaming {
			m.input += value.Content
		}
		return nil, "", false
	case tea.MouseWheelMsg:
		if m.modalActive() {
			return nil, "", false
		}
		switch value.Button {
		case tea.MouseWheelUp:
			m.cursor = normalizedCursor(m.cursor-1, len(m.entries))
		case tea.MouseWheelDown:
			m.cursor = normalizedCursor(m.cursor+1, len(m.entries))
		}
		return nil, "", false
	case tea.MouseClickMsg:
		if m.modalActive() || value.Button != tea.MouseLeft {
			return nil, "", false
		}
		// tab=0, frame border=1, title=2, blank=3, rows start at y=4.
		idx := m.scroll + (value.Y - 4)
		if idx >= 0 && idx < len(m.entries) {
			m.cursor = idx
		}
		return nil, "", false
	case tea.KeyPressMsg:
		return m.handleKey(value)
	}
	return nil, "", false
}

func (m *profilesModel) handleKey(key tea.KeyPressMsg) (tea.Cmd, string, bool) {
	if m.importing {
		return m.handleImportKey(key)
	}
	if m.renaming {
		return m.handleRenameKey(key)
	}
	if m.confirmDeleteID != "" {
		return m.handleConfirmDeleteKey(key)
	}
	switch key.Code {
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

func (m *profilesModel) View() string {
	var output strings.Builder
	title := []textSegment{segment(stTitle, "Profiles")}
	if m.confirmDeleteID != "" {
		title = append(title, segment(stErr, "  CONFIRM DELETE (y/d confirm, esc cancel)"))
	}
	output.WriteString(renderTextLine(m.width, title...) + "\n\n")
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
		output.WriteString(renderTextLine(m.width, segment(stMuted, "[i] import from file or URL")))
		return output.String()
	}

	listHeight := m.height - 7
	if listHeight < 3 {
		listHeight = 3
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
		cursor := "  "
		cursorStyle := stPlain
		if i == m.cursor {
			cursor, cursorStyle = "\u25b8 ", stMark
		}
		active, activeStyle := " ", stPlain
		if entry.ID == m.activeID {
			active, activeStyle = "●", stMark
		}
		name := termtext.PadRight(entry.Name, nameWidth)
		nameStyle := stPlain
		if i == m.cursor {
			nameStyle = lipgloss.NewStyle().Bold(true)
		}
		output.WriteString(renderTextLine(m.width,
			segment(cursorStyle, cursor),
			segment(activeStyle, active),
			segment(stPlain, " "),
			segment(stCyan, strings.ToUpper(string(entry.Kind))),
			segment(stPlain, " "),
			segment(nameStyle, name),
			segment(stPlain, " "),
			segment(stMuted, entry.UpdatedAt.Format("2006-01-02")),
		) + "\n")
	}

	output.WriteString("\n")
	if entry, ok := m.entryAt(m.cursor); ok {
		output.WriteString(renderTextLine(m.width, segment(stMuted, "file: "), segment(stBase, entry.File)) + "\n")
		if entry.Kind == profiles.KindURL {
			output.WriteString(renderTextLine(m.width, segment(stMuted, "url:  "), segment(stBase, entry.URL)) + "\n")
		}
		if entry.Subscription != nil {
			sub := &api.SubscriptionInfo{
				Upload:   entry.Subscription.Upload,
				Download: entry.Subscription.Download,
				Total:    entry.Subscription.Total,
				Expire:   entry.Subscription.Expire,
			}
			if summary := formatSubscriptionSummary(sub); summary != "" {
				output.WriteString(renderTextLine(m.width, segment(stMuted, "sub:  "), segment(stCyan, summary)) + "\n")
			}
		}
		output.WriteString(renderTextLine(m.width, segment(stMuted, "time: "), segment(stMuted, entry.UpdatedAt.Format("2006-01-02 15:04:05"))) + "\n")
	}
	return output.String()
}
