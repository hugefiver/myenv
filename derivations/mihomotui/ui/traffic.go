package ui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"mihomotui/api"
	"mihomotui/internal/termtext"
)

const trafficHistoryCap = 60

type trafficMsg struct {
	generation requestID
	t          api.Traffic
	err        error
	end        bool
}

type memoryMsg struct {
	generation requestID
	m          api.Memory
}

type trafficModel struct {
	ctx        context.Context
	cli        *api.Client
	bus        *messageBus
	cur        api.Traffic
	totalUp    int64
	totalDn    int64
	maxUp      int64
	maxDn      int64
	upHist     []int64
	dnHist     []int64
	mem        api.Memory
	maxMem     uint64
	hasMem     bool
	cancel     context.CancelFunc
	generation requestID
	send       func(tea.Msg)
	errText    string
	width      int
	height     int
}

func newTrafficModel(ctx context.Context, cli *api.Client, bus *messageBus) *trafficModel {
	return &trafficModel{
		ctx:    ctx,
		cli:    cli,
		bus:    bus,
		upHist: make([]int64, 0, trafficHistoryCap),
		dnHist: make([]int64, 0, trafficHistoryCap),
	}
}

func (m *trafficModel) start(send func(tea.Msg)) tea.Cmd {
	ctx, generation := beginStream(m.ctx, m.bus, streamTraffic, &m.generation, &m.cancel)
	m.bus.AdvanceStream(streamMemory, generation)
	m.send = send
	m.errText = ""
	cli := m.cli
	go func() {
		ch := make(chan api.Traffic, 16)
		errCh := make(chan error, 1)
		go func() { errCh <- cli.StreamTraffic(ctx, ch) }()
		for {
			select {
			case <-ctx.Done():
				return
			case t := <-ch:
				send(trafficMsg{generation: generation, t: t})
			case err := <-errCh:
				if ctx.Err() == nil && !streamCanceled(err) {
					send(trafficMsg{generation: generation, err: err, end: true})
				}
				return
			}
		}
	}()
	go func() {
		ch := make(chan api.Memory, 8)
		errCh := make(chan error, 1)
		go func() { errCh <- cli.StreamMemory(ctx, ch) }()
		for {
			select {
			case <-ctx.Done():
				return
			case mem := <-ch:
				send(memoryMsg{generation: generation, m: mem})
			case <-errCh:
				return
			}
		}
	}()
	return nil
}

func (m *trafficModel) stop() {
	stopStream(&m.generation, &m.cancel)
}

func appendHistory(hist []int64, val int64) []int64 {
	if len(hist) >= trafficHistoryCap {
		copy(hist, hist[1:])
		hist[len(hist)-1] = val
		return hist
	}
	return append(hist, val)
}

func (m *trafficModel) Update(msg tea.Msg) (tea.Cmd, string, bool) {
	switch v := msg.(type) {
	case memoryMsg:
		if v.generation != m.generation {
			return nil, "", false
		}
		m.mem = v.m
		m.hasMem = true
		if v.m.Inuse > m.maxMem {
			m.maxMem = v.m.Inuse
		}
	case trafficMsg:
		if v.generation != m.generation {
			return nil, "", false
		}
		if v.err != nil {
			if streamCanceled(v.err) {
				return nil, "", false
			}
			m.errText = termtext.SingleLine(v.err.Error())
			return nil, "traffic: " + m.errText, true
		}
		if v.end {
			m.errText = "stream ended unexpectedly"
			return nil, "traffic: " + m.errText, true
		}
		m.errText = ""
		m.cur = v.t
		m.totalUp = v.t.UpTotal
		m.totalDn = v.t.DownTotal
		m.upHist = appendHistory(m.upHist, v.t.Up)
		m.dnHist = appendHistory(m.dnHist, v.t.Down)
		if v.t.Up > m.maxUp {
			m.maxUp = v.t.Up
		}
		if v.t.Down > m.maxDn {
			m.maxDn = v.t.Down
		}
	case tea.KeyPressMsg:
		if v.String() == "r" {
			return m.start(m.send), "traffic retrying", false
		}
	}
	return nil, "", false
}

func (m *trafficModel) View() string {
	var b strings.Builder
	writeLine := func(parts ...textSegment) {
		b.WriteString(renderTextLine(m.width, parts...) + "\n")
	}
	header := []textSegment{segment(stTitle, "Traffic"), segment(stMuted, "  r=retry")}
	if m.errText != "" {
		header = append(header, segment(stErr, "  error="+m.errText))
	}
	writeLine(header...)
	b.WriteString("\n")
	barW := 40
	if m.width > 16 && m.width-12 < barW {
		barW = m.width - 12
	}
	if barW < 10 {
		barW = 10
	}
	sparkW := trafficHistoryCap
	if m.width > 16 && m.width-12 < sparkW {
		sparkW = m.width - 12
	}
	if sparkW < 10 {
		sparkW = 10
	}

	up, upRest := bar(m.cur.Up, m.maxUp, barW)
	writeLine(segment(stBase, "Upload   "), segment(stOK, humanBytes(m.cur.Up)+"/s"))
	writeLine(segment(stBase, "         "), segment(stOK, up), segment(stMuted, upRest))
	writeLine(segment(stMuted, "  60s    "), segment(stCyan, sparkline(m.upHist, sparkW)))
	b.WriteString("\n")

	down, downRest := bar(m.cur.Down, m.maxDn, barW)
	writeLine(segment(stBase, "Download "), segment(stOK, humanBytes(m.cur.Down)+"/s"))
	writeLine(segment(stBase, "         "), segment(stOK, down), segment(stMuted, downRest))
	writeLine(segment(stMuted, "  60s    "), segment(stOK, sparkline(m.dnHist, sparkW)))
	b.WriteString("\n")

	writeLine(segment(stMuted, "peak ↑"+humanBytes(m.maxUp)+"/s  ↓"+humanBytes(m.maxDn)+"/s"))
	writeLine(segment(stMuted, "session ↑"+humanBytes(m.totalUp)+"  ↓"+humanBytes(m.totalDn)))
	if m.hasMem {
		memLine := "memory " + humanBytes(int64(m.mem.Inuse)) + "  peak " + humanBytes(int64(m.maxMem))
		if m.mem.Oslimit > 0 {
			memLine += "  limit " + humanBytes(int64(m.mem.Oslimit))
		}
		writeLine(segment(stCyan, memLine))
	}
	return strings.TrimRight(b.String(), "\n")
}

func bar(v, max int64, w int) (string, string) {
	if max <= 0 {
		return "", strings.Repeat("·", w)
	}
	n := int(float64(v) / float64(max) * float64(w))
	if n > w {
		n = w
	}
	return strings.Repeat("█", n), strings.Repeat("·", w-n)
}

var sparkBlocks = [...]rune{'▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}

func sparkline(values []int64, width int) string {
	if width <= 0 {
		return ""
	}
	if len(values) == 0 {
		return strings.Repeat("·", width)
	}
	start := 0
	if len(values) > width {
		start = len(values) - width
	}
	slice := values[start:]
	var maxVal int64
	for _, v := range slice {
		if v > maxVal {
			maxVal = v
		}
	}
	var b strings.Builder
	for i := len(slice); i < width; i++ {
		b.WriteRune('·')
	}
	for _, v := range slice {
		if maxVal <= 0 || v <= 0 {
			b.WriteRune('▁')
			continue
		}
		idx := int(float64(v) / float64(maxVal) * float64(len(sparkBlocks)-1))
		if idx < 0 {
			idx = 0
		}
		if idx >= len(sparkBlocks) {
			idx = len(sparkBlocks) - 1
		}
		b.WriteRune(sparkBlocks[idx])
	}
	return b.String()
}
