package ui

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"

	"mihomotui/api"
	"mihomotui/internal/termtext"
)

type rulesLoadedMsg struct {
	RequestID requestID
	Target    string
	Rules     []api.Rule
	Providers map[string]api.RuleProvider
	Err       error
}

type ruleProviderUpdatedMsg struct {
	RequestID requestID
	Target    string
	What      string
	Err       error
}

type ruleRow struct {
	typ     string
	payload string
	proxy   string
	size    int
}

type ruleProviderRow struct {
	rawName     string
	name        string
	vehicleType string
	behavior    string
	format      string
	ruleCount   int
	updatedAt   string
}

type rulesModel struct {
	ctx            context.Context
	cli            *api.Client
	loadRequests   requestTracker
	updateRequests requestTracker
	rules          []ruleRow
	providers      []ruleProviderRow
	focus          pane // paneLeft = rules, paneRight = rule providers
	ruleCursor     int
	ruleScroll     int
	provCursor     int
	provScroll     int
	searching      bool
	search         string
	dns            dnsQueryState
	width          int
	height         int
}

const rulesLoadTarget = "rules"

func newRulesModel(ctx context.Context, cli *api.Client) *rulesModel {
	return &rulesModel{ctx: ctx, cli: cli, dns: newDNSQueryState()}
}

func (m *rulesModel) helpMode() string {
	if m.dns.open {
		return "dns"
	}
	if m.searching {
		return "search"
	}
	if m.focus == paneRight {
		return "providers"
	}
	return ""
}

func (m *rulesModel) modalActive() bool {
	return m.searching || m.dns.open
}

func (m *rulesModel) load() tea.Cmd {
	id := m.loadRequests.Begin(rulesLoadTarget)
	cli := m.cli
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(m.ctx, reqTimeout)
		defer cancel()
		type rRes struct {
			rules []api.Rule
			err   error
		}
		type pRes struct {
			providers map[string]api.RuleProvider
			err       error
		}
		rCh := make(chan rRes, 1)
		pCh := make(chan pRes, 1)
		go func() {
			rules, err := cli.Rules(ctx)
			rCh <- rRes{rules: rules, err: err}
		}()
		go func() {
			providers, err := cli.RuleProviders(ctx)
			if api.IsStatusCode(err, http.StatusNotFound) {
				err = nil
			}
			pCh <- pRes{providers: providers, err: err}
		}()
		rr := <-rCh
		pr := <-pCh
		return rulesLoadedMsg{
			RequestID: id,
			Target:    rulesLoadTarget,
			Rules:     rr.rules,
			Providers: pr.providers,
			Err:       errors.Join(rr.err, pr.err),
		}
	}
}

func (m *rulesModel) ingest(rules []api.Rule, providers map[string]api.RuleProvider) {
	rows := make([]ruleRow, 0, len(rules))
	for _, r := range rules {
		rows = append(rows, ruleRow{
			typ:     termtext.SingleLine(r.Type),
			payload: termtext.SingleLine(r.Payload),
			proxy:   termtext.SingleLine(r.Proxy),
			size:    r.Size,
		})
	}
	m.rules = rows

	provs := make([]ruleProviderRow, 0, len(providers))
	for name, p := range providers {
		rawName := p.Name
		if rawName == "" {
			rawName = name
		}
		provs = append(provs, ruleProviderRow{
			rawName:     rawName,
			name:        termtext.SingleLine(rawName),
			vehicleType: termtext.SingleLine(p.VehicleType),
			behavior:    termtext.SingleLine(p.Behavior),
			format:      termtext.SingleLine(p.Format),
			ruleCount:   p.RuleCount,
			updatedAt:   p.UpdatedAt,
		})
	}
	sort.Slice(provs, func(i, j int) bool {
		return provs[i].name < provs[j].name
	})
	m.providers = provs
	m.clampCursors()
}

func (m *rulesModel) visibleRules() []ruleRow {
	query := strings.ToLower(strings.TrimSpace(m.search))
	if query == "" {
		return m.rules
	}
	out := make([]ruleRow, 0, len(m.rules))
	for _, r := range m.rules {
		if strings.Contains(strings.ToLower(r.typ), query) ||
			strings.Contains(strings.ToLower(r.payload), query) ||
			strings.Contains(strings.ToLower(r.proxy), query) {
			out = append(out, r)
		}
	}
	return out
}

func (m *rulesModel) visibleProviders() []ruleProviderRow {
	query := strings.ToLower(strings.TrimSpace(m.search))
	if query == "" {
		return m.providers
	}
	out := make([]ruleProviderRow, 0, len(m.providers))
	for _, p := range m.providers {
		if strings.Contains(strings.ToLower(p.name), query) ||
			strings.Contains(strings.ToLower(p.behavior), query) ||
			strings.Contains(strings.ToLower(p.vehicleType), query) {
			out = append(out, p)
		}
	}
	return out
}

func (m *rulesModel) clampCursors() {
	rn := len(m.visibleRules())
	if rn == 0 {
		m.ruleCursor, m.ruleScroll = 0, 0
	} else {
		if m.ruleCursor < 0 {
			m.ruleCursor = 0
		}
		if m.ruleCursor >= rn {
			m.ruleCursor = rn - 1
		}
	}
	pn := len(m.visibleProviders())
	if pn == 0 {
		m.provCursor, m.provScroll = 0, 0
	} else {
		if m.provCursor < 0 {
			m.provCursor = 0
		}
		if m.provCursor >= pn {
			m.provCursor = pn - 1
		}
	}
}

func (m *rulesModel) Update(msg tea.Msg) (tea.Cmd, string, bool) {
	switch v := msg.(type) {
	case rulesLoadedMsg:
		if !m.loadRequests.IsCurrent(v.RequestID, v.Target) {
			return nil, "", false
		}
		if v.Err != nil {
			return nil, "rules load failed: " + v.Err.Error(), true
		}
		m.ingest(v.Rules, v.Providers)
		return nil, fmt.Sprintf("loaded %d rules, %d providers", len(m.rules), len(m.providers)), false
	case ruleProviderUpdatedMsg:
		if !m.updateRequests.IsCurrent(v.RequestID, v.Target) {
			return nil, "", false
		}
		if v.Err != nil {
			return nil, v.What + " failed: " + v.Err.Error(), true
		}
		return m.load(), v.What, false
	case dnsQueryMsg:
		status, isErr := m.dns.handleResult(v)
		return nil, status, isErr
	case tea.PasteMsg:
		if m.dns.open {
			m.dns.handlePaste(v)
			return nil, "", false
		}
		if m.searching {
			m.search += v.Content
			m.clampCursors()
		}
		return nil, "", false
	case tea.MouseWheelMsg:
		if m.dns.open {
			return nil, "", false
		}
		if m.focus == paneLeft {
			rows := m.visibleRules()
			switch v.Button {
			case tea.MouseWheelUp:
				if m.ruleCursor > 0 {
					m.ruleCursor--
				}
			case tea.MouseWheelDown:
				if m.ruleCursor+1 < len(rows) {
					m.ruleCursor++
				}
			}
		} else {
			provs := m.visibleProviders()
			switch v.Button {
			case tea.MouseWheelUp:
				if m.provCursor > 0 {
					m.provCursor--
				}
			case tea.MouseWheelDown:
				if m.provCursor+1 < len(provs) {
					m.provCursor++
				}
			}
		}
		return nil, "", false
	case tea.MouseClickMsg:
		if m.dns.open || v.Button != tea.MouseLeft {
			return nil, "", false
		}
		// tab=0, frame border=1, title=2, blank=3, header=4, rows start at y=5.
		if m.focus == paneLeft {
			rows := m.visibleRules()
			idx := m.ruleScroll + (v.Y - 5)
			if idx >= 0 && idx < len(rows) {
				m.ruleCursor = idx
			}
		} else {
			provs := m.visibleProviders()
			idx := m.provScroll + (v.Y - 5)
			if idx >= 0 && idx < len(provs) {
				m.provCursor = idx
			}
		}
		return nil, "", false
	case tea.KeyPressMsg:
		if m.dns.open {
			return m.dns.handleKey(m.ctx, m.cli, v)
		}
		if m.searching {
			return m.handleSearchKey(v)
		}
		return m.handleKey(v)
	}
	return nil, "", false
}

func (m *rulesModel) handleSearchKey(k tea.KeyPressMsg) (tea.Cmd, string, bool) {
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
	m.clampCursors()
	return nil, "", false
}

func (m *rulesModel) handleKey(k tea.KeyPressMsg) (tea.Cmd, string, bool) {
	switch k.String() {
	case "tab", "p":
		if m.focus == paneLeft {
			m.focus = paneRight
		} else {
			m.focus = paneLeft
		}
		m.clampCursors()
		return nil, "", false
	case "/":
		m.searching = true
		m.search = ""
		m.clampCursors()
		return nil, "search rules:", false
	case "esc":
		if m.search != "" {
			m.search = ""
			m.clampCursors()
			return nil, "search cleared", false
		}
	case "D":
		m.dns.startOpen()
		return nil, "dns query: enter domain", false
	case "r":
		return m.load(), "refreshing rules", false
	case "up", "k":
		if m.focus == paneLeft {
			if m.ruleCursor > 0 {
				m.ruleCursor--
			}
		} else if m.provCursor > 0 {
			m.provCursor--
		}
	case "down", "j":
		if m.focus == paneLeft {
			if m.ruleCursor+1 < len(m.visibleRules()) {
				m.ruleCursor++
			}
		} else if m.provCursor+1 < len(m.visibleProviders()) {
			m.provCursor++
		}
	case "home", "g":
		if m.focus == paneLeft {
			m.ruleCursor = 0
		} else {
			m.provCursor = 0
		}
	case "end", "G":
		if m.focus == paneLeft {
			if n := len(m.visibleRules()); n > 0 {
				m.ruleCursor = n - 1
			}
		} else if n := len(m.visibleProviders()); n > 0 {
			m.provCursor = n - 1
		}
	case "u":
		if m.focus != paneRight {
			return nil, "press tab to switch to rule providers", false
		}
		provs := m.visibleProviders()
		if m.provCursor >= 0 && m.provCursor < len(provs) {
			prov := provs[m.provCursor]
			id := m.updateRequests.Begin(prov.rawName)
			cli := m.cli
			return func() tea.Msg {
				ctx, cancel := context.WithTimeout(m.ctx, 10*reqTimeout)
				defer cancel()
				err := cli.UpdateRuleProvider(ctx, prov.rawName)
				return ruleProviderUpdatedMsg{RequestID: id, Target: prov.rawName, What: "updated rule provider " + prov.name, Err: err}
			}, "updating rule provider " + prov.name, false
		}
	case "U":
		if len(m.providers) == 0 {
			return nil, "no rule providers", false
		}
		names := make([]string, 0, len(m.providers))
		for _, p := range m.providers {
			names = append(names, p.rawName)
		}
		id := m.updateRequests.Begin("__all__")
		cli := m.cli
		return func() tea.Msg {
			ctx, cancel := context.WithTimeout(m.ctx, 20*reqTimeout)
			defer cancel()
			var errs []error
			for _, name := range names {
				if err := cli.UpdateRuleProvider(ctx, name); err != nil {
					errs = append(errs, fmt.Errorf("%s: %w", name, err))
				}
			}
			return ruleProviderUpdatedMsg{
				RequestID: id,
				Target:    "__all__",
				What:      fmt.Sprintf("updated %d rule providers", len(names)),
				Err:       errors.Join(errs...),
			}
		}, fmt.Sprintf("updating %d rule providers", len(names)), false
	}
	return nil, "", false
}

func (m *rulesModel) View() string {
	if m.dns.open {
		return m.dns.render(m.width)
	}
	var b strings.Builder
	rulesLabel, provsLabel := stMuted, stMuted
	if m.focus == paneLeft {
		rulesLabel = stTitle
	} else {
		provsLabel = stTitle
	}
	title := []textSegment{
		segment(rulesLabel, fmt.Sprintf("Rules (%d)", len(m.rules))),
		segment(stMuted, "  |  "),
		segment(provsLabel, fmt.Sprintf("Providers (%d)", len(m.providers))),
	}
	if m.searching || m.search != "" {
		tag := "/" + termtext.Truncate(m.search, m.width)
		if m.searching {
			tag += "_"
		}
		title = append(title, segment(stMark, "  "+tag))
	}
	b.WriteString(renderTextLine(m.width, title...) + "\n\n")

	view := m.height - 3
	if view < 1 {
		view = 1
	}

	if m.focus == paneLeft {
		rows := m.visibleRules()
		b.WriteString(renderTextLine(m.width, segment(stMuted, termtext.PadRight("  TYPE", 20)+termtext.PadRight("PAYLOAD", 44)+"PROXY")) + "\n")
		if len(rows) == 0 {
			b.WriteString(renderTextLine(m.width, segment(stMuted, "no rules")))
			return b.String()
		}
		m.ruleScroll = clampScroll(m.ruleCursor, m.ruleScroll, view, len(rows))
		end := m.ruleScroll + view
		if end > len(rows) {
			end = len(rows)
		}
		for i := m.ruleScroll; i < end; i++ {
			r := rows[i]
			selected := i == m.ruleCursor
			cur, curStyle, rowStyle := "  ", stPlain, stPlain
			if selected {
				cur, curStyle = "▸ ", stSelMark
				rowStyle = stSelName
			}
			payload := r.payload
			if r.size > 0 {
				payload += fmt.Sprintf(" (%d)", r.size)
			}
			parts := []textSegment{
				segment(curStyle, cur),
				segment(stCyan, termtext.PadRight(r.typ, 18)),
				segment(rowStyle, termtext.PadRight(payload, 44)),
				segment(stOK, r.proxy),
			}
			if i > m.ruleScroll {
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

	provs := m.visibleProviders()
	b.WriteString(renderTextLine(m.width, segment(stMuted, termtext.PadRight("  PROVIDER", 28)+termtext.PadRight("BEHAVIOR", 12)+termtext.PadRight("VEHICLE", 10)+termtext.PadRight("RULES", 10)+"UPDATED")) + "\n")
	if len(provs) == 0 {
		b.WriteString(renderTextLine(m.width, segment(stMuted, "no rule providers")))
		return b.String()
	}
	m.provScroll = clampScroll(m.provCursor, m.provScroll, view, len(provs))
	end := m.provScroll + view
	if end > len(provs) {
		end = len(provs)
	}
	for i := m.provScroll; i < end; i++ {
		p := provs[i]
		selected := i == m.provCursor
		cur, curStyle, rowStyle := "  ", stPlain, stPlain
		metaStyle := stMuted
		if selected {
			cur, curStyle = "▸ ", stSelMark
			rowStyle = stSelName
			metaStyle = stBase
		}
		parts := []textSegment{
			segment(curStyle, cur),
			segment(rowStyle, termtext.PadRight(p.name, 26)),
			segment(stCyan, termtext.PadRight(p.behavior, 12)),
			segment(metaStyle, termtext.PadRight(p.vehicleType, 10)),
			segment(stOK, termtext.PadRight(formatInt(p.ruleCount), 10)),
			segment(metaStyle, shortTimestamp(p.updatedAt)),
		}
		if i > m.provScroll {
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
