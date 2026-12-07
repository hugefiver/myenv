package ui

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"mihomotui/api"
	"mihomotui/internal/termtext"
)

type proxySort uint8

const (
	proxySortDelay proxySort = iota
	proxySortName
	proxySortProvider
	proxySortCount
)

func (s proxySort) String() string {
	switch s {
	case proxySortName:
		return "name"
	case proxySortProvider:
		return "provider"
	default:
		return "delay"
	}
}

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
	searching       bool
	search          string
	sortBy          proxySort
	width           int
	height          int
}

const proxiesLoadTarget = "proxies"

func newProxiesModel(ctx context.Context, cli *api.Client) *proxiesModel {
	return &proxiesModel{ctx: ctx, cli: cli}
}

func (m *proxiesModel) helpMode() string {
	if m.searching {
		return "search"
	}
	return ""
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
	Action    string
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
		return compareProxyRows(rows[i], rows[j], proxySortDelay)
	})
	m.rows = rows
	m.clampCursor()
}

func compareProxyRows(a, b proxyRow, sortBy proxySort) bool {
	switch sortBy {
	case proxySortName:
		if a.name != b.name {
			return a.name < b.name
		}
		return delaySortRank(a.delay) < delaySortRank(b.delay)
	case proxySortProvider:
		if a.provider != b.provider {
			return a.provider < b.provider
		}
		if delaySortRank(a.delay) != delaySortRank(b.delay) {
			return delaySortRank(a.delay) < delaySortRank(b.delay)
		}
		return a.name < b.name
	default:
		di, dj := delaySortRank(a.delay), delaySortRank(b.delay)
		if di != dj {
			return di < dj
		}
		return a.name < b.name
	}
}

func (m *proxiesModel) visibleRows() []proxyRow {
	query := strings.ToLower(strings.TrimSpace(m.search))
	if query == "" && m.sortBy == proxySortDelay {
		return m.rows
	}
	out := make([]proxyRow, 0, len(m.rows))
	for _, r := range m.rows {
		if query != "" &&
			!strings.Contains(strings.ToLower(r.name), query) &&
			!strings.Contains(strings.ToLower(r.typ), query) &&
			!strings.Contains(strings.ToLower(r.provider), query) {
			continue
		}
		out = append(out, r)
	}
	if m.sortBy != proxySortDelay {
		sort.SliceStable(out, func(i, j int) bool {
			return compareProxyRows(out[i], out[j], m.sortBy)
		})
	}
	return out
}

func (m *proxiesModel) clampCursor() {
	n := len(m.visibleRows())
	if n == 0 {
		m.cursor = 0
		m.scroll = 0
		return
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= n {
		m.cursor = n - 1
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
			for i := range m.rows {
				if m.rows[i].rawName == v.Node {
					m.rows[i].delay = -1
				}
			}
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
		action := v.Action
		if action == "" {
			action = "updated provider"
		}
		if v.Err != nil {
			return nil, action + ": " + v.Err.Error(), true
		}
		return m.load(), action + " " + termtext.SingleLine(v.Provider), false
	case tea.PasteMsg:
		if m.searching {
			m.search += v.Content
			m.clampCursor()
		}
		return nil, "", false
	case tea.MouseWheelMsg:
		rows := m.visibleRows()
		switch v.Button {
		case tea.MouseWheelUp:
			if m.cursor > 0 {
				m.cursor--
			}
		case tea.MouseWheelDown:
			if m.cursor+1 < len(rows) {
				m.cursor++
			}
		}
		return nil, "", false
	case tea.MouseClickMsg:
		if v.Button == tea.MouseLeft {
			rows := m.visibleRows()
			// tab=0, frame border=1, title=2, optional provider bar=3, blank, rows start at y=4 or 5.
			startY := 4
			if m.selectedProviderLine(rows) != "" {
				startY = 5
			}
			idx := m.scroll + (v.Y - startY)
			if idx >= 0 && idx < len(rows) {
				m.cursor = idx
			}
		}
		return nil, "", false
	case tea.KeyPressMsg:
		return m.handleKey(v)
	}
	return nil, "", false
}

func (m *proxiesModel) handleSearchKey(k tea.KeyPressMsg) (tea.Cmd, string, bool) {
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
	m.clampCursor()
	return nil, "", false
}

func (m *proxiesModel) handleKey(k tea.KeyPressMsg) (tea.Cmd, string, bool) {
	if m.searching {
		return m.handleSearchKey(k)
	}
	rows := m.visibleRows()
	switch k.String() {
	case "/":
		m.searching = true
		m.search = ""
		m.clampCursor()
		return nil, "search proxies:", false
	case "esc":
		if m.search != "" {
			m.search = ""
			m.clampCursor()
			return nil, "search cleared", false
		}
	case "s":
		m.sortBy = (m.sortBy + 1) % proxySortCount
		m.clampCursor()
		return nil, "sort by " + m.sortBy.String(), false
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < len(rows)-1 {
			m.cursor++
		}
	case "home", "g":
		m.cursor = 0
	case "end", "G":
		if len(rows) > 0 {
			m.cursor = len(rows) - 1
		}
	case "r":
		return m.load(), "refreshing", false
	case "u":
		if m.cursor >= 0 && m.cursor < len(rows) {
			row := rows[m.cursor]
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
				return providerUpdatedMsg{RequestID: id, Provider: provider, Action: "updated provider", Err: err}
			}, "updating provider " + termtext.SingleLine(provider), false
		}
	case "U":
		names := m.updatableProviders()
		if len(names) == 0 {
			return nil, "no updatable proxy providers", false
		}
		id := m.updateRequests.Begin("__all__")
		cli := m.cli
		return func() tea.Msg {
			ctx, cancel := context.WithTimeout(m.ctx, 20*reqTimeout)
			defer cancel()
			var errs []error
			for _, name := range names {
				if err := cli.UpdateProxyProvider(ctx, name); err != nil {
					errs = append(errs, fmt.Errorf("%s: %w", name, err))
				}
			}
			return providerUpdatedMsg{
				RequestID: id,
				Provider:  "__all__",
				Action:    fmt.Sprintf("updated %d providers", len(names)),
				Err:       errors.Join(errs...),
			}
		}, fmt.Sprintf("updating %d providers", len(names)), false
	case "H":
		if m.cursor >= 0 && m.cursor < len(rows) {
			row := rows[m.cursor]
			if row.provider == "" {
				return nil, "proxy has no provider", false
			}
			id := m.updateRequests.Begin("hc:" + row.provider)
			cli := m.cli
			provider := row.provider
			return func() tea.Msg {
				ctx, cancel := context.WithTimeout(m.ctx, 20*reqTimeout)
				defer cancel()
				err := cli.HealthCheckProxyProvider(ctx, provider)
				return providerUpdatedMsg{RequestID: id, Provider: "hc:" + provider, Action: "healthchecked provider", Err: err}
			}, "healthchecking provider " + termtext.SingleLine(provider), false
		}
	case "d", "t":
		if m.cursor >= 0 && m.cursor < len(rows) {
			row := rows[m.cursor]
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

func (m *proxiesModel) updatableProviders() []string {
	var names []string
	for name, p := range m.providers {
		if p.VehicleType == "Compatible" || p.VehicleType == "" {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (m *proxiesModel) selectedProviderLine(rows []proxyRow) string {
	if len(m.providers) == 0 {
		return ""
	}
	var provider api.ProxyProvider
	found := false
	if m.cursor >= 0 && m.cursor < len(rows) && rows[m.cursor].provider != "" {
		provider, found = m.providers[rows[m.cursor].provider]
	}
	if !found {
		return ""
	}
	parts := []string{"@" + termtext.SingleLine(provider.Name)}
	if provider.VehicleType != "" {
		parts = append(parts, "["+termtext.SingleLine(provider.VehicleType)+"]")
	}
	parts = append(parts, fmt.Sprintf("%d nodes", len(provider.Proxies)))
	if sub := formatSubscriptionSummary(provider.SubscriptionInfo); sub != "" {
		parts = append(parts, sub)
	}
	if provider.UpdatedAt != "" {
		parts = append(parts, "updated="+shortTimestamp(provider.UpdatedAt))
	}
	return strings.Join(parts, "  ")
}

func formatSubscriptionSummary(sub *api.SubscriptionInfo) string {
	if sub == nil {
		return ""
	}
	used := sub.Upload + sub.Download
	var parts []string
	if sub.Total > 0 {
		rem := sub.Total - used
		if rem < 0 {
			rem = 0
		}
		parts = append(parts, fmt.Sprintf("used %s/%s (rem %s)", humanBytes(used), humanBytes(sub.Total), humanBytes(rem)))
	} else if used > 0 {
		parts = append(parts, "used "+humanBytes(used))
	}
	if sub.Expire > 0 {
		parts = append(parts, "exp "+time.Unix(sub.Expire, 0).Format("2006-01-02"))
	}
	return strings.Join(parts, "  ")
}

func shortTimestamp(raw string) string {
	raw = termtext.SingleLine(raw)
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t.Local().Format("01-02 15:04")
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.Local().Format("01-02 15:04")
	}
	return raw
}

func (m *proxiesModel) View() string {
	rows := m.visibleRows()
	var b strings.Builder
	title := []textSegment{
		segment(stTitle, "Proxies"),
		segment(stMuted, "  "+formatInt(len(rows))+"/"+formatInt(len(m.rows))),
		segment(stMuted, "  sort="+m.sortBy.String()),
	}
	if m.searching || m.search != "" {
		tag := "/" + termtext.Truncate(m.search, m.width)
		if m.searching {
			tag += "_"
		}
		title = append(title, segment(stMark, "  "+tag))
	}
	b.WriteString(renderTextLine(m.width, title...) + "\n")

	headerLines := 2
	if pLine := m.selectedProviderLine(rows); pLine != "" {
		b.WriteString(renderTextLine(m.width, segment(stCyan, pLine)) + "\n")
		headerLines = 3
	}
	b.WriteString("\n")

	if len(rows) == 0 {
		if m.search != "" {
			b.WriteString(renderTextLine(m.width, segment(stMuted, "no matching proxies")))
		} else {
			b.WriteString(renderTextLine(m.width, segment(stMuted, "no proxies (press r)")))
		}
		return b.String()
	}

	view := m.height - headerLines
	if view < 1 {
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
		cur := "  "
		curStyle := stPlain
		nameStyle := stPlain
		typeStyle := stMuted
		if selected {
			cur, curStyle = "▸ ", stSelMark
			nameStyle = stSelName
			typeStyle = stBase
		}
		typePart := "  [" + r.typ + "]"
		provPart := ""
		if r.provider != "" {
			provPart = "  @" + termtext.SingleLine(r.provider)
		}
		delayPart := ""
		delaySegStyle := stPlain
		if r.delay > 0 {
			delayPart = "  " + itoaMs(r.delay)
			delaySegStyle = delayStyle(r.delay)
		} else if r.delay < 0 {
			delayPart = "  timeout"
			delaySegStyle = stErr
		}
		nameText := r.name
		if m.width > 0 {
			suffixW := termtext.Width(typePart) + termtext.Width(provPart) + termtext.Width(delayPart)
			nameMax := m.width - termtext.Width(cur) - suffixW
			if nameMax < 12 && m.width > 16 {
				nameMax = min(12, m.width-termtext.Width(cur))
			}
			if nameMax > 0 {
				nameText = termtext.Truncate(r.name, nameMax)
			}
		}
		parts := []textSegment{
			segment(curStyle, cur),
			segment(nameStyle, nameText),
			segment(typeStyle, typePart),
		}
		if provPart != "" {
			parts = append(parts, segment(stCyan, provPart))
		}
		if delayPart != "" {
			parts = append(parts, segment(delaySegStyle, delayPart))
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
	return b.String()
}
