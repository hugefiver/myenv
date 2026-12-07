package ui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"mihomotui/api"
	"mihomotui/internal/termtext"
)

type logEntryMsg struct {
	generation requestID
	entry      api.LogEntry
	err        error
	end        bool
}

const (
	maxLogEntries   = 1000
	maxLogTextBytes = 4 << 20
)

type logVisualLine struct {
	typ  string
	text string
}

type logsModel struct {
	ctx        context.Context
	cli        *api.Client
	bus        *messageBus
	entries    []api.LogEntry
	cancel     context.CancelFunc
	generation requestID
	send       func(tea.Msg)
	level      string
	auto       bool
	searching  bool
	search     string
	scroll     int
	width      int
	height     int
	textBytes  int
	dropped    uint64
	errText    string
}

func newLogsModel(ctx context.Context, cli *api.Client, bus *messageBus) *logsModel {
	return &logsModel{ctx: ctx, cli: cli, bus: bus, level: "info", auto: true}
}

func (m *logsModel) helpMode() string {
	if m.searching {
		return "search"
	}
	return ""
}

func (m *logsModel) start(send func(tea.Msg)) tea.Cmd {
	ctx, generation := beginStream(m.ctx, m.bus, streamLogs, &m.generation, &m.cancel)
	m.send = send
	m.errText = ""
	cli := m.cli
	level := m.level
	go func() {
		ch := make(chan api.LogEntry, 32)
		errCh := make(chan error, 1)
		go func() { errCh <- cli.StreamLogs(ctx, level, ch) }()
		for {
			select {
			case <-ctx.Done():
				return
			case e := <-ch:
				send(logEntryMsg{generation: generation, entry: e})
			case err := <-errCh:
				if ctx.Err() == nil && !streamCanceled(err) {
					send(logEntryMsg{generation: generation, err: err, end: true})
				}
				return
			}
		}
	}()
	return nil
}

func (m *logsModel) addDrops(count uint64) {
	m.dropped += count
}

func (m *logsModel) stop() {
	stopStream(&m.generation, &m.cancel)
}

func (m *logsModel) visibleLines() []logVisualLine {
	query := strings.ToLower(strings.TrimSpace(m.search))
	lines := make([]logVisualLine, 0, len(m.entries))
	for _, e := range m.entries {
		if query != "" &&
			!strings.Contains(strings.ToLower(e.Payload), query) &&
			!strings.Contains(strings.ToLower(e.Type), query) {
			continue
		}
		for _, part := range strings.Split(e.Payload, "\n") {
			lines = append(lines, logVisualLine{typ: e.Type, text: part})
		}
	}
	return lines
}

func (m *logsModel) clampScroll() {
	max := m.maxScroll()
	if m.scroll < 0 {
		m.scroll = 0
	}
	if m.scroll > max {
		m.scroll = max
	}
}

func (m *logsModel) Update(msg tea.Msg) (tea.Cmd, string, bool) {
	switch v := msg.(type) {
	case logEntryMsg:
		if v.generation != m.generation {
			return nil, "", false
		}
		if v.err != nil {
			if streamCanceled(v.err) {
				return nil, "", false
			}
			m.errText = termtext.SingleLine(v.err.Error())
			return nil, "logs: " + m.errText, true
		}
		if v.end {
			m.errText = "stream ended unexpectedly"
			return nil, "logs: " + m.errText, true
		}
		m.errText = ""
		m.retain(v.entry)
		if m.auto {
			m.scroll = m.maxScroll()
		}
	case tea.PasteMsg:
		if m.searching {
			m.search += v.Content
			m.clampScroll()
		}
		return nil, "", false
	case tea.MouseWheelMsg:
		switch v.Button {
		case tea.MouseWheelUp:
			m.auto = false
			if m.scroll > 0 {
				m.scroll--
			}
		case tea.MouseWheelDown:
			if m.scroll < m.maxScroll() {
				m.scroll++
			}
			if m.scroll >= m.maxScroll() {
				m.auto = true
			}
		}
		return nil, "", false
	case tea.KeyPressMsg:
		if m.searching {
			return m.handleSearchKey(v)
		}
		switch v.String() {
		case "/":
			m.searching = true
			m.search = ""
			m.clampScroll()
			return nil, "filter logs:", false
		case "esc":
			if m.search != "" {
				m.search = ""
				if m.auto {
					m.scroll = m.maxScroll()
				} else {
					m.clampScroll()
				}
				return nil, "filter cleared", false
			}
		case "r":
			return m.start(m.send), "logs retrying", false
		case "l":
			m.level = nextLogLevel(m.level)
			return m.start(m.send), "log level=" + m.level, false
		case "up", "k":
			m.auto = false
			if m.scroll > 0 {
				m.scroll--
			}
		case "down", "j":
			if m.scroll < m.maxScroll() {
				m.scroll++
			}
			if m.scroll >= m.maxScroll() {
				m.auto = true
			}
		case "pgup":
			m.auto = false
			m.scroll -= m.viewLines()
			if m.scroll < 0 {
				m.scroll = 0
			}
		case "pgdown":
			m.scroll += m.viewLines()
			if m.scroll >= m.maxScroll() {
				m.scroll = m.maxScroll()
				m.auto = true
			}
		case "home":
			m.auto = false
			m.scroll = 0
		case "a":
			m.auto = !m.auto
			if m.auto {
				m.scroll = m.maxScroll()
			}
		case "g", "G", "end":
			m.scroll = m.maxScroll()
			m.auto = true
		case "c":
			m.entries = nil
			m.textBytes = 0
			m.scroll = 0
		}
	}
	return nil, "", false
}

func (m *logsModel) handleSearchKey(k tea.KeyPressMsg) (tea.Cmd, string, bool) {
	switch k.Code {
	case tea.KeyEsc:
		m.searching = false
		m.search = ""
	case tea.KeyEnter:
		m.searching = false
	case tea.KeyBackspace:
		m.search = removeLastRune(m.search)
	default:
		m.search = appendKeyRunes(m.search, k)
	}
	if m.auto {
		m.scroll = m.maxScroll()
	} else {
		m.clampScroll()
	}
	return nil, "", false
}

func nextLogLevel(level string) string {
	switch strings.ToLower(level) {
	case "info":
		return "warning"
	case "warning":
		return "error"
	case "error":
		return "debug"
	default:
		return "info"
	}
}

func (m *logsModel) retain(entry api.LogEntry) {
	entry.Type = termtext.SingleLine(entry.Type)
	entry.Payload = termtext.Multiline(entry.Payload)
	bytes := len(entry.Type) + len(entry.Payload)
	if bytes > maxLogTextBytes {
		m.dropped++
		return
	}
	m.entries = append(m.entries, entry)
	m.textBytes += bytes
	for len(m.entries) > maxLogEntries || m.textBytes > maxLogTextBytes {
		m.textBytes -= logTextBytes(m.entries[0])
		m.entries = m.entries[1:]
		m.dropped++
	}
}

func logTextBytes(entry api.LogEntry) int {
	// Retention counts UTF-8 bytes in sanitized type and payload text.
	return len(entry.Type) + len(entry.Payload)
}

func (m *logsModel) maxScroll() int {
	view := m.viewLines()
	n := len(m.visibleLines()) - view
	if n < 0 {
		return 0
	}
	return n
}

func (m *logsModel) viewLines() int {
	v := m.height - 2
	if v < 1 {
		v = 1
	}
	return v
}

func (m *logsModel) View() string {
	var b strings.Builder
	auto := "off"
	if m.auto {
		auto = "on"
	}
	header := []textSegment{
		segment(stTitle, "Logs"),
		segment(stMuted, "  level="+m.level+"  auto="+auto),
	}
	if m.searching || m.search != "" {
		tag := "/" + termtext.Truncate(m.search, m.width)
		if m.searching {
			tag += "_"
		}
		header = append(header, segment(stMark, "  "+tag))
	}
	if m.dropped > 0 {
		header = append(header, segment(stWarn, "  dropped="+formatInt(int(m.dropped))))
	}
	if m.errText != "" {
		header = append(header, segment(stErr, "  error="+m.errText))
	}
	b.WriteString(renderTextLine(m.width, header...))
	b.WriteString("\n\n")

	lines := m.visibleLines()
	view := m.viewLines()
	max := len(lines) - view
	if max < 0 {
		max = 0
	}
	if m.auto {
		m.scroll = max
	} else if m.scroll > max {
		m.scroll = max
	}
	if m.scroll < 0 {
		m.scroll = 0
	}
	start := m.scroll
	end := start + view
	if end > len(lines) {
		end = len(lines)
	}
	for idx, line := range lines[start:end] {
		col := stBase
		switch strings.ToLower(line.typ) {
		case "debug":
			col = stMuted
		case "warning":
			col = stWarn
		case "error":
			col = stErr
		case "info":
			col = stOK
		}
		if idx > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(renderTextLine(m.width,
			segment(col, "["+line.typ+"] "),
			segment(col, line.text),
		))
	}
	if len(lines) == 0 {
		if m.search != "" {
			b.WriteString(renderTextLine(m.width, segment(stMuted, "no matching logs")))
		} else {
			b.WriteString(renderTextLine(m.width, segment(stMuted, "waiting for logs...")))
		}
	}
	return b.String()
}
