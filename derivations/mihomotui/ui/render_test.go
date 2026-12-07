package ui

import (
	"net/http"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	tea "charm.land/bubbletea/v2"
	"github.com/rivo/uniseg"

	"mihomotui/api"
	"mihomotui/internal/termtext"
	"mihomotui/profiles"
)

func TestViewsSanitizeDynamicTextAndFitTerminalWidth(t *testing.T) {
	app := newAppForTest(t, nil)
	app.width, app.height = 40, 14

	host := "東京\x1b]52;c;HOST-OSC\x07"
	process := "进程\x1bPPROCESS-DCS\x1b\\"
	groupName := "组\x1b[31m"
	node := "节点\x1bPNODE-DCS\x1b\\"
	proxyName := "代理\x1b]0;PROXY-OSC\x07"
	profileName := "配置\x1bPPROFILE-DCS\x1b\\"
	profileFile := "文件\x1b]0;FILE-OSC\x07"
	profileURL := "https://例子.invalid/\x1bPURL-DCS\x1b\\"
	logPayload := "日志\x1b]52;c;LOG-OSC\x07"
	configMode := "rule\x1bPMODE-DCS\x1b\\"

	app.groups.rows = []groupRow{{name: groupName, now: node, typ: "Selector\x1b]0;TYPE-OSC\x07"}}
	app.groups.groups = map[string]api.Proxy{groupName: {Name: groupName, Type: "Selector", Now: node, All: []string{node}}}
	app.groups.all = map[string]api.Proxy{node: {Name: node, Type: "Shadowsocks\x1b[31m"}}
	app.proxies.ingest(map[string]api.Proxy{proxyName: {Name: proxyName, Type: "Shadowsocks\x1b[31m"}}, nil)
	app.conns.ingest(api.ConnectionsSnapshot{Connections: []api.Connection{{
		ID: "connection",
		Metadata: api.ConnMeta{
			Host:            host,
			ProcessPath:     process,
			DestinationPort: "443\x1b]0;PORT-OSC\x07",
			Network:         "tcp\x1bPNET-DCS\x1b\\",
		},
		Chains: []string{node},
		Rule:   "规则\x1b]0;RULE-OSC\x07",
	}}})
	app.logs.retain(api.LogEntry{Type: "warning\x1b]0;LOGTYPE-OSC\x07", Payload: logPayload})
	app.profiles.entries = []profiles.Entry{{
		ID:        "profile",
		Name:      profileName,
		Kind:      profiles.KindURL,
		File:      profileFile,
		URL:       profileURL,
		CreatedAt: time.Unix(0, 0),
		UpdatedAt: time.Unix(0, 0),
	}}
	app.rules.ingest(
		[]api.Rule{{Type: "DOMAIN\x1b]0;RULETYPE-OSC\x07", Payload: "example.com\x1bPRULE-DCS\x1b\\", Proxy: node}},
		map[string]api.RuleProvider{"p1": {Name: "p1\x1b]0;RPROV-OSC\x07", Behavior: "domain", VehicleType: "HTTP", RuleCount: 42}},
	)
	app.config.cfg = &api.Config{Mode: configMode, LogLevel: "info\x1b]0;LEVEL-OSC\x07", Tun: api.Tun{Stack: "system\x1bPSTACK-DCS\x1b\\"}}
	app.groups.setConfig(app.config.cfg)
	app.setStatus("状态\x1b]52;c;STATUS-OSC\x07 error\x1bPERROR-DCS\x1b\\", true)

	for _, active := range []tab{tabGroups, tabProxies, tabConns, tabRules, tabLogs, tabTraffic, tabProfiles, tabConfig} {
		app.active = active
		assertSafeRenderedView(t, app.View().Content, app.width)
	}
}

func TestViewsDoNotPanicAtNarrowOrNegativeWidths(t *testing.T) {
	app := newAppForTest(t, nil)
	for _, width := range []int{1, -1} {
		for _, active := range []tab{tabGroups, tabProxies, tabConns, tabRules, tabLogs, tabTraffic, tabProfiles, tabConfig} {
			app.width, app.height, app.active = width, 1, active
			func() {
				defer func() {
					if recovered := recover(); recovered != nil {
						t.Fatalf("View() panicked at width=%d tab=%d: %v", width, active, recovered)
					}
				}()
				_ = app.View()
			}()
		}
	}
}

func assertSafeRenderedView(t *testing.T, view string, width int) {
	t.Helper()
	if !utf8.ValidString(view) {
		t.Fatalf("View() is not valid UTF-8: %q", view)
	}
	plain := termtext.Multiline(view)
	if plain != termtext.Multiline(plain) || strings.ContainsRune(plain, '\x1b') {
		t.Fatalf("View() retains an untrusted terminal control sequence: %q", view)
	}
	for _, payload := range []string{
		"HOST-OSC", "PROCESS-DCS", "NODE-DCS", "PROXY-OSC", "PROFILE-DCS",
		"FILE-OSC", "URL-DCS", "LOG-OSC", "MODE-DCS", "LEVEL-OSC", "STACK-DCS", "STATUS-OSC", "ERROR-DCS",
	} {
		if strings.Contains(plain, payload) {
			t.Fatalf("View() exposes control payload %q: %q", payload, view)
		}
	}
	for _, line := range strings.Split(plain, "\n") {
		if cells := viewCellWidth(line); cells > width {
			t.Fatalf("View() line has %d cells, exceeds %d: %q", cells, width, line)
		}
	}
	for _, line := range strings.Split(view, "\n") {
		if cells := lipgloss.Width(line); cells > width {
			t.Fatalf("View() line has lipgloss width %d, exceeds %d: %q", cells, width, termtext.SingleLine(line))
		}
	}
}

func TestViewsMatchExactTerminalDimensionsAndKeepIntactBorders(t *testing.T) {
	app := newAppForTest(t, nil)
	longNode := "🇭🇰 香港 01 | IEPL 专线高速节点 | 1.5x 倍率测试超长名称"
	secondNode := "🇯🇵 日本 02 | 东京直连低延迟节点"
	app.config.cfg = &api.Config{Mode: "rule", LogLevel: "info", Tun: api.Tun{Enable: true, Stack: "mixed"}}
	app.groups.setConfig(app.config.cfg)
	app.version = &api.VersionInfo{Meta: true, Version: "v1.19.34"}

	groups := make([]api.Proxy, 0, 30)
	allProxies := map[string]api.Proxy{
		longNode:   {Name: longNode, Type: "Shadowsocks", ProviderName: "provider-hk"},
		secondNode: {Name: secondNode, Type: "AnyTLS", ProviderName: "provider-jp"},
	}
	for i := 0; i < 30; i++ {
		gName := "分组-" + formatInt(i) + "-超长代理组名称"
		nodes := []string{longNode, secondNode}
		for j := 0; j < 25; j++ {
			n := "节点-" + formatInt(i) + "-" + formatInt(j) + " " + longNode
			nodes = append(nodes, n)
			allProxies[n] = api.Proxy{Name: n, Type: "VLESS", ProviderName: "sub-main"}
		}
		groups = append(groups, api.Proxy{Name: gName, Type: "Selector", Now: longNode, All: nodes})
	}
	app.groups.ingest(allProxies, groups)
	app.groups.delay[longNode] = 88
	app.groups.delay[secondNode] = 240
	app.proxies.providers = map[string]api.ProxyProvider{
		"provider-hk": {Name: "provider-hk", VehicleType: "HTTP", Proxies: []api.Proxy{{Name: longNode}}},
		"sub-main":    {Name: "sub-main", VehicleType: "HTTP", Proxies: []api.Proxy{{Name: secondNode}}},
	}
	app.proxies.ingest(allProxies, groups)

	conns := make([]api.Connection, 0, 30)
	for i := 0; i < 30; i++ {
		conns = append(conns, api.Connection{
			ID:       "conn-" + formatInt(i),
			Upload:   1024 * int64(i+1),
			Download: 4096 * int64(i+1),
			Metadata: api.ConnMeta{Host: "very-long-subdomain-" + formatInt(i) + ".example.com", DestinationPort: "443", Network: "tcp", Process: "chrome"},
			Rule:     "DOMAIN-SUFFIX",
			Chains:   []string{longNode},
		})
	}
	app.conns.ingest(api.ConnectionsSnapshot{Connections: conns})
	app.conns.showDetail = true

	rules := make([]api.Rule, 0, 30)
	for i := 0; i < 30; i++ {
		rules = append(rules, api.Rule{Type: "DOMAIN-SUFFIX", Payload: "example-" + formatInt(i) + ".com", Proxy: longNode})
	}
	app.rules.ingest(rules, map[string]api.RuleProvider{"p1": {Name: "p1", Behavior: "domain", VehicleType: "HTTP", RuleCount: 100}})
	for i := 0; i < 30; i++ {
		app.logs.retain(api.LogEntry{Type: "info", Payload: "log line " + formatInt(i) + " " + longNode})
	}
	app.traffic.Update(trafficMsg{t: api.Traffic{Up: 2048, Down: 8192, UpTotal: 4096, DownTotal: 16384}})
	app.traffic.Update(memoryMsg{m: api.Memory{Inuse: 32 << 20}})

	for _, size := range [][2]int{{40, 14}, {80, 24}, {100, 28}, {120, 32}} {
		w, h := size[0], size[1]
		app.Update(tea.WindowSizeMsg{Width: w, Height: h})
		for _, active := range []tab{tabGroups, tabProxies, tabConns, tabRules, tabLogs, tabTraffic, tabProfiles, tabConfig} {
			app.active = active
			rendered := app.View().Content
			assertSafeRenderedView(t, rendered, w)
			lines := strings.Split(rendered, "\n")
			if len(lines) != h {
				t.Fatalf("size %dx%d tab %d rendered %d lines, want %d", w, h, active, len(lines), h)
			}
			topBorder := termtext.SingleLine(lines[1])
			bottomBorder := termtext.SingleLine(lines[h-3])
			if !strings.HasPrefix(topBorder, "╭") || !strings.HasSuffix(topBorder, "╮") {
				t.Fatalf("size %dx%d tab %d outer top border broken: %q", w, h, active, topBorder)
			}
			if !strings.HasPrefix(bottomBorder, "╰") || !strings.HasSuffix(bottomBorder, "╯") {
				t.Fatalf("size %dx%d tab %d outer bottom border broken: %q", w, h, active, bottomBorder)
			}
			if active == tabGroups && w >= 50 {
				paneTop := termtext.SingleLine(lines[3])
				paneBottom := termtext.SingleLine(lines[h-4])
				if strings.Count(paneTop, "╭") != 2 || strings.Count(paneTop, "╮") != 2 {
					t.Fatalf("size %dx%d groups inner top pane borders broken: %q", w, h, paneTop)
				}
				if strings.Count(paneBottom, "╰") != 2 || strings.Count(paneBottom, "╯") != 2 {
					t.Fatalf("size %dx%d groups inner bottom pane borders broken: %q", w, h, paneBottom)
				}
			}
		}
	}
}

func TestSelectedProxyEntriesRenderHighlightAndGroupSwitchResetsRightScroll(t *testing.T) {
	app := newAppForTest(t, nil)
	app.Update(tea.WindowSizeMsg{Width: 100, Height: 24})

	app.proxies.ingest(map[string]api.Proxy{
		"hk-01": {Name: "hk-01", Type: "Shadowsocks"},
		"jp-02": {Name: "jp-02", Type: "AnyTLS"},
	}, nil)
	app.active = tabProxies
	pLines := strings.Split(app.proxies.View(), "\n")
	var selectedLine, unselectedLine string
	for _, line := range pLines {
		plain := termtext.SingleLine(line)
		if strings.Contains(plain, "hk-01") {
			selectedLine = line
		}
		if strings.Contains(plain, "jp-02") {
			unselectedLine = line
		}
	}
	if !strings.Contains(selectedLine, "48;5;24") {
		t.Fatalf("selected proxy line missing highlight background: %q", selectedLine)
	}
	if strings.Contains(unselectedLine, "48;5;24") {
		t.Fatalf("unselected proxy line unexpectedly highlighted: %q", unselectedLine)
	}

	app.groups.ingest(
		map[string]api.Proxy{
			"hk-01": {Name: "hk-01", Type: "Shadowsocks"},
			"jp-02": {Name: "jp-02", Type: "AnyTLS"},
		},
		[]api.Proxy{
			{Name: "GroupA", Type: "Selector", Now: "hk-01", All: []string{"hk-01", "jp-02"}},
			{Name: "GroupB", Type: "Selector", Now: "jp-02", All: []string{"jp-02", "hk-01"}},
		},
	)
	app.groups.focus = paneRight
	app.groups.rightCursor = 1
	app.groups.rightScroll = 1
	gView := app.groups.View()
	if !strings.Contains(gView, "48;5;24") {
		t.Fatalf("groups right pane selected proxy missing highlight background: %q", gView)
	}
	app.groups.focus = paneLeft
	app.groups.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if app.groups.leftCursor != 1 || app.groups.rightCursor != 0 || app.groups.rightScroll != 0 {
		t.Fatalf("switching group did not reset right pane state: left=%d right=%d scroll=%d", app.groups.leftCursor, app.groups.rightCursor, app.groups.rightScroll)
	}
}

func TestProfileRuntimeActivationTriggersSilentConfigRefresh(t *testing.T) {
	app := newAppForTest(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/configs" {
			_, _ = w.Write([]byte(`{"mode":"global","tun":{"enable":true}}`))
			return
		}
		http.NotFound(w, r)
	}))
	app.active = tabProfiles
	req, ok := app.profiles.beginProfileRequest(profileRequestActivation, "p1")
	if !ok {
		t.Fatal("beginProfileRequest failed")
	}

	_, cmd := app.Update(profileResultMsg{
		request:        req,
		entry:          profiles.Entry{ID: "p1", Name: "work.yaml"},
		persisted:      true,
		runtimeApplied: true,
	})
	if app.status != "activated: work.yaml" {
		t.Fatalf("status = %q, want activated: work.yaml", app.status)
	}
	if cmd == nil {
		t.Fatal("runtime activation did not schedule silent config reload")
	}
	// Run batch/command and deliver configLoadedMsg.
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, sub := range batch {
			if sub != nil {
				app.Update(sub())
			}
		}
	} else if msg != nil {
		app.Update(msg)
	}
	if app.config.cfg == nil || app.config.cfg.Mode != "global" {
		t.Fatalf("config not refreshed after activation: %+v", app.config.cfg)
	}
	if app.status != "activated: work.yaml" {
		t.Fatalf("silent config refresh overwrote status: %q", app.status)
	}
}

func viewCellWidth(text string) int {
	width := 0
	for graphemes := uniseg.NewGraphemes(text); graphemes.Next(); {
		width += graphemes.Width()
	}
	return width
}
