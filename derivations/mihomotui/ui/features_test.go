package ui

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	tea "charm.land/bubbletea/v2"

	"mihomotui/api"
	"mihomotui/internal/termtext"
)

func TestConnectionsPauseFilterSortDetailAndFilteredClose(t *testing.T) {
	var closed []string
	app := newAppForTest(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			closed = append(closed, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		http.NotFound(w, r)
	}))
	app.width, app.height = 120, 26
	app.active = tabConns

	app.conns.ingest(api.ConnectionsSnapshot{
		Connections: []api.Connection{
			{
				ID:       "c-fast",
				Upload:   100,
				Download: 900,
				Metadata: api.ConnMeta{Host: "alpha.example", DestinationPort: "443", Network: "tcp", Process: "curl", ProcessPath: "/usr/bin/curl"},
				Rule:     "DOMAIN",
				Chains:   []string{"PROXY"},
			},
			{
				ID:       "c-slow",
				Upload:   10,
				Download: 20,
				Metadata: api.ConnMeta{Host: "beta.example", DestinationPort: "443", Network: "udp", Process: "firefox"},
				Rule:     "MATCH",
				Chains:   []string{"DIRECT"},
			},
		},
	})
	if app.conns.cursor != 0 {
		t.Fatalf("default cursor = %d, want 0 (top connection)", app.conns.cursor)
	}

	// Pause ignores subsequent snapshots.
	app.Update(tea.KeyPressMsg{Code: 'p', Text: "p"})
	app.Update(connsSnapMsg{generation: app.conns.generation, snap: api.ConnectionsSnapshot{UploadTotal: 99999}})
	if app.conns.upTotal == 99999 || !app.conns.paused {
		t.Fatal("paused connections accepted snapshot")
	}

	// Detail panel shows process and path.
	app.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	detailView := termtext.Multiline(app.conns.View())
	if !strings.Contains(detailView, "/usr/bin/curl") || !strings.Contains(detailView, "Detail") {
		t.Fatalf("detail view missing process path: %q", detailView)
	}

	// Filter to "beta" and close filtered only via X -> f.
	app.Update(tea.KeyPressMsg{Code: '/', Text: "/"})
	for _, r := range "beta" {
		app.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	app.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if got := app.conns.visibleRows(); len(got) != 1 || got[0].id != "c-slow" {
		t.Fatalf("filtered rows = %+v, want only c-slow", got)
	}
	app.Update(tea.KeyPressMsg{Code: 'X', Text: "X"})
	_, cmd := app.Update(tea.KeyPressMsg{Code: 'f', Text: "f"})
	if cmd == nil {
		t.Fatal("close filtered returned nil cmd")
	}
	app.Update(cmd())
	if len(closed) != 1 || closed[0] != "/connections/c-slow" {
		t.Fatalf("closed filtered = %v, want [/connections/c-slow]", closed)
	}
}

func TestRulesTabProvidersUpdateDNSQueryAndMouseTabClick(t *testing.T) {
	var updatedProviders int32
	app := newAppForTest(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/version":
			_, _ = w.Write([]byte(`{"meta":true,"version":"v1.19.34"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/configs":
			_, _ = w.Write([]byte(`{"mode":"rule","tun":{"enable":true,"stack":"mixed"},"unified-delay":false}`))
		case r.Method == http.MethodGet && r.URL.Path == "/rules":
			_, _ = w.Write([]byte(`{"rules":[{"type":"DOMAIN-SUFFIX","payload":"github.com","proxy":"PROXY"}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/providers/rules":
			_, _ = w.Write([]byte(`{"providers":{"reject":{"name":"reject","vehicleType":"HTTP","behavior":"domain","ruleCount":50}}}`))
		case r.Method == http.MethodPut && r.URL.Path == "/providers/rules/reject":
			atomic.AddInt32(&updatedProviders, 1)
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/dns/query":
			_, _ = w.Write([]byte(`{"Status":0,"Answer":[{"name":"github.com.","type":1,"TTL":120,"data":"140.82.114.4"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	app.width, app.height = 120, 24

	// Load version + config and verify top bar summary.
	app.Update(app.loadVersion()())
	app.Update(app.config.load()())
	view := termtext.Multiline(app.View().Content)
	if !strings.Contains(view, "mihomo v1.19.34") {
		t.Fatalf("top bar missing kernel version: %q", view)
	}

	// Click "4 Rules" tab on top row Y=0.
	rulesX := len(" 1 Groups  2 Proxies  3 Conns ") + 2
	_, cmd := app.Update(tea.MouseClickMsg{X: rulesX, Y: 0, Button: tea.MouseLeft})
	if app.active != tabRules || cmd == nil {
		t.Fatalf("mouse click tab switch failed: active=%d cmd=%v", app.active, cmd != nil)
	}
	app.Update(cmd())
	if len(app.rules.rules) != 1 || len(app.rules.providers) != 1 {
		t.Fatalf("rules=%d providers=%d, want 1/1", len(app.rules.rules), len(app.rules.providers))
	}

	// Switch to providers pane and update provider.
	app.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	_, cmd = app.Update(tea.KeyPressMsg{Code: 'u', Text: "u"})
	if cmd == nil {
		t.Fatal("rule provider update returned nil cmd")
	}
	app.Update(cmd())
	if atomic.LoadInt32(&updatedProviders) != 1 {
		t.Fatalf("updatedProviders = %d, want 1", updatedProviders)
	}

	// Open DNS query modal and resolve github.com.
	app.Update(tea.KeyPressMsg{Code: 'D', Text: "D"})
	for _, r := range "github.com" {
		app.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	_, cmd = app.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("DNS query returned nil cmd")
	}
	app.Update(cmd())
	dnsView := termtext.Multiline(app.rules.View())
	if !strings.Contains(dnsView, "140.82.114.4") {
		t.Fatalf("DNS modal missing answer IP: %q", dnsView)
	}
}

func TestLogsFilterAndMultilineVisualScroll(t *testing.T) {
	m := newLogsModel(context.Background(), nil, newMessageBus())
	m.width, m.height = 80, 10
	m.retain(api.LogEntry{Type: "info", Payload: "alpha\nline2\nline3"})
	m.retain(api.LogEntry{Type: "warning", Payload: "beta match"})
	if got := len(m.visibleLines()); got != 4 {
		t.Fatalf("visual lines = %d, want 4", got)
	}
	m.search = "beta"
	if got := len(m.visibleLines()); got != 1 || m.visibleLines()[0].text != "beta match" {
		t.Fatalf("filtered visual lines = %+v", m.visibleLines())
	}
}

func TestGroupsSortHideTimeoutAndProxiesHealthcheck(t *testing.T) {
	var healthchecks int32
	app := newAppForTest(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/providers/proxies/sub/healthcheck":
			atomic.AddInt32(&healthchecks, 1)
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/proxies":
			_, _ = w.Write([]byte(`{"proxies":{}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/group":
			_, _ = w.Write([]byte(`{"proxies":[]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/providers/proxies":
			_, _ = w.Write([]byte(`{"providers":{"sub":{"name":"sub","vehicleType":"HTTP","subscriptionInfo":{"Upload":1024,"Download":2048,"Total":1048576,"Expire":1800000000},"proxies":[{"name":"hk","type":"AnyTLS"}]}}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	app.width, app.height = 100, 24

	// Groups sort by delay and hide timed-out nodes.
	app.groups.ingest(
		map[string]api.Proxy{"n1": {Name: "n1"}, "n2": {Name: "n2"}, "n3": {Name: "n3"}},
		[]api.Proxy{{Name: "Proxy", Type: "Selector", Now: "n1", All: []string{"n1", "n2", "n3"}}},
	)
	app.groups.delay["n1"] = 250
	app.groups.delay["n2"] = -1
	app.groups.delay["n3"] = 50
	app.groups.handleKey(tea.KeyPressMsg{Code: 's', Text: "s"})
	nodes := app.groups.visibleNodes()
	if len(nodes) != 3 || nodes[0] != "n3" || nodes[1] != "n1" || nodes[2] != "n2" {
		t.Fatalf("sorted nodes = %v, want [n3 n1 n2]", nodes)
	}
	app.groups.handleKey(tea.KeyPressMsg{Code: 'f', Text: "f"})
	nodes = app.groups.visibleNodes()
	if len(nodes) != 2 || nodes[0] != "n3" || nodes[1] != "n1" {
		t.Fatalf("filtered nodes = %v, want [n3 n1]", nodes)
	}

	// Proxies provider healthcheck + subscription display.
	app.active = tabProxies
	app.Update(app.proxies.load()())
	pView := termtext.Multiline(app.proxies.View())
	if !strings.Contains(pView, "@sub") || !strings.Contains(pView, "used ") {
		t.Fatalf("proxies view missing provider subscription summary: %q", pView)
	}
	_, cmd := app.Update(tea.KeyPressMsg{Code: 'H', Text: "H"})
	if cmd == nil {
		t.Fatal("H healthcheck returned nil cmd")
	}
	app.Update(cmd())
	if atomic.LoadInt32(&healthchecks) != 1 {
		t.Fatalf("provider healthchecks = %d, want 1", healthchecks)
	}
}

func TestTrafficSparklineMemoryAndConfigTunStackUnifiedDelay(t *testing.T) {
	tm := newTrafficModel(context.Background(), nil, newMessageBus())
	tm.width, tm.height = 100, 24
	tm.Update(trafficMsg{t: api.Traffic{Up: 1024, Down: 4096, UpTotal: 1024, DownTotal: 4096}})
	tm.Update(trafficMsg{t: api.Traffic{Up: 2048, Down: 8192, UpTotal: 3072, DownTotal: 12288}})
	tm.Update(memoryMsg{m: api.Memory{Inuse: 64 << 20}})
	tView := termtext.Multiline(tm.View())
	if !strings.Contains(tView, "60s") || !strings.Contains(tView, "memory 64.0M") {
		t.Fatalf("traffic view missing sparkline or memory: %q", tView)
	}

	var patches []string
	app := newAppForTest(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/configs":
			_, _ = w.Write([]byte(`{"mode":"rule","tun":{"enable":true,"stack":"mixed"},"unified-delay":false}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/configs":
			buf := make([]byte, 256)
			n, _ := r.Body.Read(buf)
			patches = append(patches, string(buf[:n]))
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	app.active = tabConfig
	app.Update(app.config.load()())
	_, cmd := app.Update(tea.KeyPressMsg{Code: 'k', Text: "k"})
	app.Update(cmd())
	_, cmd = app.Update(tea.KeyPressMsg{Code: 'u', Text: "u"})
	app.Update(cmd())
	joined := strings.Join(patches, "\n")
	if !strings.Contains(joined, `"stack":"system"`) || !strings.Contains(joined, `"unified-delay":true`) {
		t.Fatalf("config patches = %q", joined)
	}
}

func TestProfileRenameAndSubscriptionDisplay(t *testing.T) {
	model, store, _, closeServer := newProfileTestModel(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Subscription-Userinfo", "upload=1024; download=2048; total=1048576; expire=1800000000")
		_, _ = w.Write([]byte("port: 7890\n"))
	}))
	defer closeServer()
	model.width, model.height = 100, 24

	entry, err := store.ImportURL(context.Background(), model.cliURLForTest("/sub.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	model.syncFromStore()
	view := termtext.Multiline(model.View())
	if !strings.Contains(view, "sub:") || !strings.Contains(view, "used ") {
		t.Fatalf("profiles view missing subscription info: %q", view)
	}

	// Rename entry via r -> backspace all -> type "my-sub" -> enter.
	model.handleKey(tea.KeyPressMsg{Code: 'r', Text: "r"})
	model.input = "my-sub"
	cmd, _, isErr := model.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil || isErr {
		t.Fatalf("rename submit failed: cmd=%v isErr=%v", cmd != nil, isErr)
	}
	status, isErr := executeProfileCommand(t, model, cmd)
	if isErr || status != "renamed: my-sub" {
		t.Fatalf("rename status = %q, err=%v", status, isErr)
	}
	snap := store.Snapshot()
	if snap.Profiles[0].ID != entry.ID || snap.Profiles[0].Name != "my-sub" {
		t.Fatalf("renamed snapshot = %+v", snap)
	}
}
