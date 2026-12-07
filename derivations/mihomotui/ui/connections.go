package ui

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"mihomotui/api"
	"mihomotui/internal/termtext"
)

type connsSnapMsg struct {
	generation requestID
	snap       api.ConnectionsSnapshot
	err        error
	end        bool
}

type connClosedMsg struct {
	RequestID requestID
	Target    string
	What      string
	Err       error
}

type connSort uint8

const (
	connSortRate connSort = iota
	connSortTotal
	connSortTime
	connSortHost
	connSortCount
)

func (s connSort) String() string {
	switch s {
	case connSortTotal:
		return "total"
	case connSortTime:
		return "time"
	case connSortHost:
		return "host"
	default:
		return "rate"
	}
}

type connRow struct {
	id          string
	target      string
	host        string
	sniffHost   string
	source      string
	destination string
	network     string
	connType    string
	inbound     string
	dnsMode     string
	process     string
	processPath string
	rule        string
	rulePayload string
	chain       string
	start       string
	startTime   time.Time
	up          int64
	down        int64
	upRate      int64
	downRate    int64
}

type connsModel struct {
	ctx             context.Context
	cli             *api.Client
	bus             *messageBus
	closeRequests   requestTracker
	rows            []connRow
	prev            map[string]connRow
	prevTime        time.Time
	cancel          context.CancelFunc
	generation      requestID
	send            func(tea.Msg)
	errText         string
	cursor          int
	scroll          int
	follow          bool
	paused          bool
	searching       bool
	search          string
	sortBy          connSort
	showDetail      bool
	confirmCloseAll bool
	upTotal         int64
	dnTotal         int64
	memory          uint64
	width           int
	height          int
}

func newConnsModel(ctx context.Context, cli *api.Client, bus *messageBus) *connsModel {
	return &connsModel{ctx: ctx, cli: cli, bus: bus, prev: map[string]connRow{}, follow: false}
}

func (m *connsModel) helpMode() string {
	if m.searching {
		return "search"
	}
	if m.confirmCloseAll {
		return "confirm"
	}
	if m.showDetail {
		return "detail"
	}
	return ""
}

func (m *connsModel) start(send func(tea.Msg)) tea.Cmd {
	ctx, generation := beginStream(m.ctx, m.bus, streamConnections, &m.generation, &m.cancel)
	m.send = send
	m.errText = ""
	cli := m.cli
	go func() {
		ch := make(chan api.ConnectionsSnapshot, 8)
		errCh := make(chan error, 1)
		go func() { errCh <- cli.StreamConnections(ctx, ch) }()
		for {
			select {
			case <-ctx.Done():
				return
			case s := <-ch:
				send(connsSnapMsg{generation: generation, snap: s})
			case err := <-errCh:
				if ctx.Err() == nil && !streamCanceled(err) {
					send(connsSnapMsg{generation: generation, err: err, end: true})
				}
				return
			}
		}
	}()
	return nil
}

func (m *connsModel) stop() {
	stopStream(&m.generation, &m.cancel)
}

func (m *connsModel) ingest(s api.ConnectionsSnapshot) {
	now := time.Now()
	dt := now.Sub(m.prevTime).Seconds()
	if m.prevTime.IsZero() || dt <= 0 {
		dt = 1
	}
	m.upTotal = s.UploadTotal
	m.dnTotal = s.DownloadTotal
	m.memory = s.Memory
	rows := make([]connRow, 0, len(s.Connections))
	next := make(map[string]connRow, len(s.Connections))
	for _, c := range s.Connections {
		rawHost := termtext.SingleLine(c.Metadata.Host)
		sniffHost := termtext.SingleLine(c.Metadata.SniffHost)
		destIP := termtext.SingleLine(c.Metadata.DestinationIP)
		destPort := termtext.SingleLine(c.Metadata.DestinationPort)
		host := rawHost
		if host == "" {
			host = sniffHost
		}
		if host == "" {
			host = destIP
		}
		target := host + ":" + destPort
		source := termtext.SingleLine(c.Metadata.SourceIP)
		if p := termtext.SingleLine(c.Metadata.SourcePort); p != "" {
			source += ":" + p
		}
		destination := destIP
		if destPort != "" {
			destination += ":" + destPort
		}
		chain := termtext.SingleLine(strings.Join(c.Chains, "→"))
		start := termtext.SingleLine(c.Start)
		parsedStart, _ := time.Parse(time.RFC3339Nano, c.Start)
		r := connRow{
			id:          c.ID,
			target:      target,
			host:        rawHost,
			sniffHost:   sniffHost,
			source:      source,
			destination: destination,
			network:     termtext.SingleLine(c.Metadata.Network),
			connType:    termtext.SingleLine(c.Metadata.Type),
			inbound:     termtext.SingleLine(c.Metadata.InboundName),
			dnsMode:     termtext.SingleLine(c.Metadata.DNSMode),
			process:     termtext.SingleLine(c.Metadata.Process),
			processPath: termtext.SingleLine(c.Metadata.ProcessPath),
			rule:        termtext.SingleLine(c.Rule),
			rulePayload: termtext.SingleLine(c.RulePayload),
			chain:       chain,
			start:       start,
			startTime:   parsedStart,
			up:          c.Upload,
			down:        c.Download,
		}
		if p, ok := m.prev[c.ID]; ok {
			if c.Upload >= p.up {
				r.upRate = int64(float64(c.Upload-p.up) / dt)
			}
			if c.Download >= p.down {
				r.downRate = int64(float64(c.Download-p.down) / dt)
			}
		}
		rows = append(rows, r)
		next[c.ID] = r
	}
	m.rows = rows
	m.prev = next
	m.prevTime = now
	m.normalizeCursor()
}

func (m *connsModel) visibleRows() []connRow {
	query := strings.ToLower(strings.TrimSpace(m.search))
	out := make([]connRow, 0, len(m.rows))
	for _, r := range m.rows {
		if query != "" && !connMatches(r, query) {
			continue
		}
		out = append(out, r)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		switch m.sortBy {
		case connSortTotal:
			ta, tb := a.up+a.down, b.up+b.down
			if ta != tb {
				return ta > tb
			}
		case connSortTime:
			if !a.startTime.Equal(b.startTime) {
				return a.startTime.After(b.startTime)
			}
		case connSortHost:
			if a.target != b.target {
				return strings.ToLower(a.target) < strings.ToLower(b.target)
			}
		default:
			ra, rb := a.downRate+a.upRate, b.downRate+b.upRate
			if ra != rb {
				return ra > rb
			}
		}
		if a.up+a.down != b.up+b.down {
			return a.up+a.down > b.up+b.down
		}
		return a.id < b.id
	})
	return out
}

func connMatches(r connRow, query string) bool {
	fields := []string{
		r.target,
		r.rule,
		r.rulePayload,
		r.chain,
		r.process,
		r.processPath,
		r.network,
		r.source,
		r.destination,
		r.inbound,
	}
	for _, f := range fields {
		if f != "" && strings.Contains(strings.ToLower(f), query) {
			return true
		}
	}
	return false
}

func (m *connsModel) normalizeCursor() {
	rows := m.visibleRows()
	if len(rows) == 0 {
		m.cursor, m.scroll = 0, 0
		return
	}
	if m.cursor >= len(rows) {
		m.cursor = len(rows) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}

func (m *connsModel) Update(msg tea.Msg) (tea.Cmd, string, bool) {
	switch v := msg.(type) {
	case connsSnapMsg:
		if v.generation != m.generation {
			return nil, "", false
		}
		if v.err != nil {
			if streamCanceled(v.err) {
				return nil, "", false
			}
			m.errText = termtext.SingleLine(v.err.Error())
			return nil, "connections: " + m.errText, true
		}
		if v.end {
			m.errText = "stream ended unexpectedly"
			return nil, "connections: " + m.errText, true
		}
		m.errText = ""
		if m.paused {
			return nil, "", false
		}
		m.ingest(v.snap)
		if m.follow {
			rows := m.visibleRows()
			if len(rows) > 0 {
				m.cursor = len(rows) - 1
			}
		}
	case connClosedMsg:
		if !m.closeRequests.IsCurrent(v.RequestID, v.Target) {
			return nil, "", false
		}
		if v.Err != nil {
			return nil, v.What + " failed: " + v.Err.Error(), true
		}
		return nil, v.What, false
	case tea.PasteMsg:
		if m.searching {
			m.search += v.Content
			m.normalizeCursor()
		}
		return nil, "", false
	case tea.MouseWheelMsg:
		rows := m.visibleRows()
		if len(rows) == 0 {
			return nil, "", false
		}
		switch v.Button {
		case tea.MouseWheelUp:
			if m.cursor > 0 {
				m.cursor--
			}
			m.follow = false
		case tea.MouseWheelDown:
			if m.cursor < len(rows)-1 {
				m.cursor++
			}
		}
		return nil, "", false
	case tea.MouseClickMsg:
		if v.Button != tea.MouseLeft {
			return nil, "", false
		}
		// Header is at top (tab=0, border=1, title=2, blank=3, colHeader=4, rows start at y=5).
		rows := m.visibleRows()
		idx := m.scroll + (v.Y - 5)
		if idx >= 0 && idx < len(rows) {
			m.cursor = idx
			m.follow = false
		}
		return nil, "", false
	case tea.KeyPressMsg:
		return m.handleKey(v)
	}
	return nil, "", false
}

func (m *connsModel) handleKey(v tea.KeyPressMsg) (tea.Cmd, string, bool) {
	if m.searching {
		switch v.Code {
		case tea.KeyEsc:
			m.searching = false
			m.search = ""
			m.normalizeCursor()
		case tea.KeyEnter:
			m.searching = false
			m.normalizeCursor()
		case tea.KeyBackspace:
			m.search = removeLastRune(m.search)
			m.normalizeCursor()
		default:
			m.search = appendKeyRunes(m.search, v)
			m.normalizeCursor()
		}
		return nil, "", false
	}

	if m.confirmCloseAll {
		m.confirmCloseAll = false
		switch v.String() {
		case "y", "X":
			id := m.closeRequests.Begin("all")
			cli := m.cli
			return func() tea.Msg {
				ctx, cancel := context.WithTimeout(m.ctx, reqTimeout)
				defer cancel()
				err := cli.CloseAllConnections(ctx)
				return connClosedMsg{RequestID: id, Target: "all", What: "closed all connections", Err: err}
			}, "closing all connections", false
		case "f":
			if strings.TrimSpace(m.search) != "" {
				rows := m.visibleRows()
				if len(rows) == 0 {
					return nil, "no filtered connections to close", false
				}
				ids := make([]string, 0, len(rows))
				for _, r := range rows {
					ids = append(ids, r.id)
				}
				reqID := m.closeRequests.Begin("filtered")
				cli := m.cli
				return func() tea.Msg {
					ctx, cancel := context.WithTimeout(m.ctx, 3*reqTimeout)
					defer cancel()
					var errs []error
					for _, cid := range ids {
						if err := cli.CloseConnection(ctx, cid); err != nil {
							errs = append(errs, err)
						}
					}
					return connClosedMsg{
						RequestID: reqID,
						Target:    "filtered",
						What:      "closed " + formatInt(len(ids)) + " filtered connections",
						Err:       errors.Join(errs...),
					}
				}, "closing filtered connections", false
			}
		}
		return nil, "close canceled", false
	}

	rows := m.visibleRows()
	switch v.String() {
	case "/":
		m.searching = true
		return nil, "filter connections:", false
	case "esc":
		if m.showDetail {
			m.showDetail = false
			return nil, "", false
		}
		if m.search != "" {
			m.search = ""
			m.normalizeCursor()
			return nil, "filter cleared", false
		}
	case "p", "space":
		m.paused = !m.paused
		if m.paused {
			return nil, "connections paused", false
		}
		return nil, "connections resumed", false
	case "s":
		m.sortBy = (m.sortBy + 1) % connSortCount
		m.normalizeCursor()
		return nil, "sort=" + m.sortBy.String(), false
	case "enter":
		if len(rows) > 0 {
			m.showDetail = !m.showDetail
		}
	case "r":
		m.paused = false
		return m.start(m.send), "connections retrying", false
	case "x":
		if m.cursor >= 0 && m.cursor < len(rows) {
			row := rows[m.cursor]
			id := m.closeRequests.Begin(row.id)
			cli := m.cli
			return func() tea.Msg {
				ctx, cancel := context.WithTimeout(m.ctx, reqTimeout)
				defer cancel()
				err := cli.CloseConnection(ctx, row.id)
				return connClosedMsg{RequestID: id, Target: row.id, What: "closed " + row.target, Err: err}
			}, "closing " + row.target, false
		}
	case "X":
		m.confirmCloseAll = true
		if strings.TrimSpace(m.search) != "" {
			return nil, "close ALL? press y/X=all, f=filtered, esc=cancel", false
		}
		return nil, "close ALL connections? press y/X to confirm, esc to cancel", false
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
		m.follow = false
	case "down", "j":
		if m.cursor < len(rows)-1 {
			m.cursor++
		}
		if len(rows) > 0 && m.cursor >= len(rows)-1 {
			m.follow = false
		}
	case "g", "home":
		m.cursor = 0
		m.follow = false
	case "G", "end":
		if len(rows) > 0 {
			m.cursor = len(rows) - 1
		}
		m.follow = true
	}
	return nil, "", false
}

func (m *connsModel) View() string {
	var b strings.Builder
	rows := m.visibleRows()
	if m.cursor >= len(rows) && len(rows) > 0 {
		m.cursor = len(rows) - 1
	}
	title := []textSegment{
		segment(stTitle, "Connections"),
		segment(stMuted, "  ("+formatInt(len(rows))+"/"+formatInt(len(m.rows))+")"),
		segment(stMuted, "  ↑"+humanBytes(m.upTotal)+" ↓"+humanBytes(m.dnTotal)),
	}
	if m.memory > 0 {
		title = append(title, segment(stMuted, "  mem="+humanBytes(int64(m.memory))))
	}
	title = append(title, segment(stMuted, "  sort="+m.sortBy.String()))
	if m.paused {
		title = append(title, segment(stWarn, "  PAUSED"))
	}
	if m.searching || m.search != "" {
		tag := "/" + termtext.Truncate(m.search, m.width)
		if m.searching {
			tag += "_"
		}
		title = append(title, segment(stMark, "  "+tag))
	}
	if m.confirmCloseAll {
		prompt := "  CONFIRM CLOSE ALL (y/X, esc cancel)"
		if strings.TrimSpace(m.search) != "" {
			prompt = "  CONFIRM CLOSE (y/X=all, f=filtered, esc cancel)"
		}
		title = append(title, segment(stErr, prompt))
	}
	if m.errText != "" {
		title = append(title, segment(stErr, "  error="+m.errText))
	}
	b.WriteString(renderTextLine(m.width, title...))
	b.WriteString("\n\n")
	header := termtext.PadRight("  TARGET", 38) + termtext.PadRight("NET", 5) + termtext.PadRight("RULE", 14) + termtext.PadRight("CHAIN", 24) + termtext.PadRight("UP/DN", 16) + "RATE"
	b.WriteString(renderTextLine(m.width, segment(stMuted, header)) + "\n")

	detailLines := 0
	if m.showDetail && len(rows) > 0 && m.cursor < len(rows) {
		detailLines = 6
	}
	view := m.height - 3 - detailLines
	if view <= 0 {
		view = 1
	}
	m.scroll = clampScroll(m.cursor, m.scroll, view, len(rows))
	end := m.scroll + view
	if end > len(rows) {
		end = len(rows)
	}
	for i := m.scroll; i < end; i++ {
		r := rows[i]
		selected := i == m.cursor
		marker := "  "
		markerStyle := stPlain
		rowStyle := stPlain
		netStyle := stMuted
		updnStyle := stMuted
		if selected {
			marker, markerStyle = "▸ ", stSelMark
			rowStyle = stSelName
			netStyle = stBase
			updnStyle = stBase
		}
		parts := []textSegment{
			segment(markerStyle, marker),
			segment(rowStyle, termtext.PadRight(r.target, 36)),
			segment(netStyle, termtext.PadRight(r.network, 5)),
			segment(stCyan, termtext.PadRight(r.rule, 14)),
			segment(stPlain, termtext.PadRight(r.chain, 24)),
			segment(updnStyle, termtext.PadRight("↑"+humanBytes(r.up)+" ↓"+humanBytes(r.down), 16)),
			segment(stOK, "↑"+humanBytes(r.upRate)+"/s ↓"+humanBytes(r.downRate)+"/s"),
		}
		if i > m.scroll {
			b.WriteByte('\n')
		}
		if selected {
			b.WriteString(renderHighlightedLine(m.width, colSelBg, parts...))
		} else {
			b.WriteString(renderTextLine(m.width, parts...))
		}
	}
	if len(rows) == 0 {
		if m.search != "" {
			b.WriteString(renderTextLine(m.width, segment(stMuted, "no matching connections")))
		} else {
			b.WriteString(renderTextLine(m.width, segment(stMuted, "no connections")))
		}
	}
	if m.showDetail && len(rows) > 0 && m.cursor < len(rows) {
		r := rows[m.cursor]
		b.WriteString("\n\n")
		b.WriteString(renderTextLine(m.width, segment(stTitle, "Detail"), segment(stMuted, "  id="+r.id+"  start="+r.start)) + "\n")
		b.WriteString(renderTextLine(m.width,
			segment(stMuted, "src:  "), segment(stBase, r.source),
			segment(stMuted, "  dst: "), segment(stBase, r.destination),
			segment(stMuted, "  type: "), segment(stBase, r.connType),
			segment(stMuted, "  in: "), segment(stBase, r.inbound),
		) + "\n")
		hostInfo := r.host
		if r.sniffHost != "" && r.sniffHost != r.host {
			if hostInfo != "" {
				hostInfo += " (sniff: " + r.sniffHost + ")"
			} else {
				hostInfo = "sniff: " + r.sniffHost
			}
		}
		b.WriteString(renderTextLine(m.width,
			segment(stMuted, "host: "), segment(stBase, hostInfo),
			segment(stMuted, "  dns: "), segment(stBase, r.dnsMode),
		) + "\n")
		ruleText := r.rule
		if r.rulePayload != "" {
			ruleText += "(" + r.rulePayload + ")"
		}
		b.WriteString(renderTextLine(m.width,
			segment(stMuted, "rule: "), segment(stCyan, ruleText),
			segment(stMuted, "  chain: "), segment(stOK, r.chain),
		) + "\n")
		proc := r.process
		if r.processPath != "" {
			if proc != "" {
				proc += "  (" + r.processPath + ")"
			} else {
				proc = r.processPath
			}
		}
		if proc == "" {
			proc = "-"
		}
		b.WriteString(renderTextLine(m.width,
			segment(stMuted, "proc: "), segment(stBase, proc),
		))
	}
	return b.String()
}
