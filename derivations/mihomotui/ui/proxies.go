package ui

import (
	"context"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"mihomotui/api"
	"mihomotui/internal/termtext"
)

type proxyRow struct {
	rawName  string
	name     string
	typ      string
	provider string
	delay    int
}

type proxiesModel struct {
	ctx             context.Context
	cli             *api.Client
	loadRequests    requestTracker
	delayRequests   requestTracker
	updateRequests  requestTracker
	proxies         map[string]api.Proxy
	providers       map[string]api.ProxyProvider
	rows            []proxyRow
	cursor          int
	scroll          int
	width           int
	height          int
}

const proxiesLoadTarget = "proxies"

func newProxiesModel(ctx context.Context, cli *api.Client) *proxiesModel {
	return &proxiesModel{ctx: ctx, cli: cli}
}

func (m *proxiesModel) load() tea.Cmd {
	id := m.loadRequests.Begin(proxiesLoadTarget)
	cli := m.cli
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(m.ctx, reqTimeout)
		defer cancel()
		catalog, err := loadProxyCatalog(ctx, cli)
		return proxiesAllMsg{
			RequestID: id,
			Target:    proxiesLoadTarget,
			Proxies:   catalog.proxies,
			Groups:    catalog.groups,
			Providers: catalog.providers,
			Err:       err,
		}
	}
}

type proxiesAllMsg struct {
	RequestID requestID
	Target    string
	Proxies   map[string]api.Proxy
	Groups    []api.Proxy
	Providers map[string]api.ProxyProvider
	Err       error
}

type proxyDelayMsg struct {
	RequestID requestID
	Node      string
	Delay     int
	Err       error
}

type providerUpdatedMsg struct {
	RequestID requestID
	Provider  string
	Err       error
}

func isLeafProxy(t string) bool {
	switch t {
	case "Direct", "Reject", "RejectDrop", "Compatible", "Pass", "PassRule", "Rematch", "Dns":
		return false
	}
	return true
}

func (m *proxiesModel) ingest(p map[string]api.Proxy, groups []api.Proxy) {
	m.proxies = p
	groupNames := make(map[string]struct{}, len(groups))
	for _, group := range groups {
		groupNames[group.Name] = struct{}{}
	}
	rows := make([]proxyRow, 0, len(p))
	for _, pr := range p {
		if _, isGroup := groupNames[pr.Name]; isGroup || !isLeafProxy(pr.Type) {
			continue
		}
		name := termtext.SingleLine(pr.Name)
		typ := termtext.SingleLine(pr.Type)
		d := 0
		if n := len(pr.History); n > 0 {
			d = pr.History[n-1].Delay
		}
		rows = append(rows, proxyRow{
			rawName:  pr.Name,
			name:     name,
			typ:      typ,
			provider: pr.ProviderName,
			delay:    d,
		})
	}
	sort.Slice(rows, func(i, j int) bool {
		di, dj := rows[i].delay, rows[j].delay
		if di == 0 {
			di = 1 << 30
		}
		if dj == 0 {
			dj = 1 << 30
		}
		if di != dj {
			return di < dj
		}
		return rows[i].name < rows[j].name
	})
	m.rows = rows
	if m.cursor >= len(m.rows) {
		m.cursor = 0
	}
}

func (m *proxiesModel) Update(msg tea.Msg) (tea.Cmd, string, bool) {
	switch v := msg.(type) {
	case proxiesAllMsg:
		if !m.loadRequests.IsCurrent(v.RequestID, v.Target) {
			return nil, "", false
		}
		if v.Err != nil {
			return nil, "load failed: " + v.Err.Error(), true
		}
		m.providers = v.Providers
		m.ingest(v.Proxies, v.Groups)
		return nil, "proxies loaded", false
	case proxyDelayMsg:
		if !m.delayRequests.IsCurrent(v.RequestID, v.Node) {
			return nil, "", false
		}
		if v.Err != nil {
			return nil, "test: " + v.Err.Error(), true
		}
		for i := range m.rows {
			if m.rows[i].rawName == v.Node {
				m.rows[i].delay = v.Delay
			}
		}
		return nil, "tested " + termtext.SingleLine(v.Node), false
	case providerUpdatedMsg:
		if !m.updateRequests.IsCurrent(v.RequestID, v.Provider) {
			return nil, "", false
		}
		if v.Err != nil {
			return nil, "provider update: " + v.Err.Error(), true
		}
		return m.load(), "updated provider " + termtext.SingleLine(v.Provider), false
	case tea.KeyPressMsg:
		return m.handleKey(v)
	}
	return nil, "", false
}

func (m *proxiesModel) handleKey(k tea.KeyPressMsg) (tea.Cmd, string, bool) {
	switch k.String() {
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < len(m.rows)-1 {
			m.cursor++
		}
	case "home", "g":
		m.cursor = 0
	case "end", "G":
		if len(m.rows) > 0 {
			m.cursor = len(m.rows) - 1
		}
	case "r":
		return m.load(), "refreshing", false
	case "u":
		if m.cursor < len(m.rows) {
			row := m.rows[m.cursor]
			if row.provider == "" {
				return nil, "proxy has no provider", false
			}
			id := m.updateRequests.Begin(row.provider)
			cli := m.cli
			provider := row.provider
			return func() tea.Msg {
				ctx, cancel := context.WithTimeout(m.ctx, 10*reqTimeout)
				defer cancel()
				err := cli.UpdateProxyProvider(ctx, provider)
				return providerUpdatedMsg{RequestID: id, Provider: provider, Err: err}
			}, "updating provider " + termtext.SingleLine(provider), false
		}
	case "d", "t":
		if m.cursor < len(m.rows) {
			row := m.rows[m.cursor]
			id := m.delayRequests.Begin(row.rawName)
			cli := m.cli
			proxies := m.proxies
			providers := m.providers
			return func() tea.Msg {
				ctx, cancel := context.WithTimeout(m.ctx, 10*reqTimeout)
				defer cancel()
				d, err := measureProxyDelay(ctx, cli, row.rawName, proxies, providers, "", "", 5000)
				return proxyDelayMsg{RequestID: id, Node: row.rawName, Delay: d, Err: err}
			}, "testing " + row.name, false
		}
	}
	return nil, "", false
}

func (m *proxiesModel) View() string {
	if len(m.rows) == 0 {
		return renderTextLine(m.width, segment(stMuted, "no proxies (press r)"))
	}
	var b strings.Builder
	b.WriteString(renderTextLine(m.width, segment(stTitle, "Proxies"), segment(stMuted, "  (d/t test, u update provider, r refresh)")) + "\n\n")
	view := m.height - 3
	if view < 1 {
		view = 1
	}
	m.scroll = clampScroll(m.cursor, m.scroll, view, len(m.rows))
	end := m.scroll + view
	if end > len(m.rows) {
		end = len(m.rows)
	}
	for i := m.scroll; i < end; i++ {
		r := m.rows[i]
		cur := "  "
		curStyle := stPlain
		nameStyle := stPlain
		if i == m.cursor {
			cur, curStyle = "▸ ", stMark
			nameStyle = lipgloss.NewStyle().Bold(true)
		}
		parts := []textSegment{
			segment(curStyle, cur),
			segment(nameStyle, termtext.Truncate(r.name, m.width)),
			segment(stMuted, "  ["+termtext.Truncate(r.typ, m.width)+"]"),
		}
		if r.provider != "" {
			parts = append(parts, segment(stCyan, "  @"+termtext.Truncate(termtext.SingleLine(r.provider), m.width)))
		}
		if r.delay > 0 {
			parts = append(parts, segment(stMuted, "  "+itoaMs(r.delay)))
		} else if r.delay < 0 {
			parts = append(parts, segment(stErr, "  timeout"))
		}
		b.WriteString(renderTextLine(m.width, parts...) + "\n")
	}
	return b.String()
}
