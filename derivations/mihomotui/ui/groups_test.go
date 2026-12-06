package ui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	tea "charm.land/bubbletea/v2"

	"mihomotui/api"
)

func TestGroupsLoadUsesGroupIdentityWhileInactive(t *testing.T) {
	var groupCalls atomic.Int32
	app := newAppForTest(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/proxies":
			_, _ = w.Write([]byte(`{"proxies":{"node":{"name":"node","type":"Shadowsocks"}}}`))
		case "/group":
			groupCalls.Add(1)
			_, _ = w.Write([]byte(`{"proxies":[{"name":"Relay","type":"Relay","now":"node","all":["node"]}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	app.active = tabTraffic

	app.Update(app.groups.load()())

	if got := groupCalls.Load(); got != 1 {
		t.Fatalf("/group calls = %d, want 1", got)
	}
	if len(app.groups.rows) != 1 || app.groups.rows[0].name != "Relay" {
		t.Fatalf("rows = %#v, want Relay from /group", app.groups.rows)
	}
}

func TestGroupsEmptyNavigationKeepsNeutralCursors(t *testing.T) {
	keys := []tea.KeyPressMsg{
		{Code: tea.KeyHome},
		{Code: tea.KeyEnd},
		{Code: tea.KeyUp},
		{Code: tea.KeyDown},
		{Code: tea.KeyLeft},
		{Code: tea.KeyRight},
		{Code: tea.KeyEnter},
		{Code: 't', Text: "t"},
		{Code: 'T', Text: "T"},
	}
	for _, tc := range []struct {
		name  string
		setup func(*groupsModel)
	}{
		{
			name: "no groups",
			setup: func(m *groupsModel) {
				m.leftCursor, m.rightCursor = -1, -1
			},
		},
		{
			name: "no nodes",
			setup: func(m *groupsModel) {
				m.rows = []groupRow{{name: "Alpha", typ: "Selector"}}
				m.all = map[string]api.Proxy{"Alpha": {Name: "Alpha", Type: "Selector"}}
				m.leftCursor, m.rightCursor, m.focus = -1, -1, paneRight
			},
		},
		{
			name: "zero search results",
			setup: func(m *groupsModel) {
				m.rows = []groupRow{{name: "Alpha", typ: "Selector"}}
				m.all = map[string]api.Proxy{"Alpha": {Name: "Alpha", Type: "Selector", All: []string{"node"}}}
				m.search = "missing"
				m.leftCursor, m.rightCursor = -1, -1
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newGroupsModel(context.Background(), nil)
			m.width, m.height = 80, 24
			tc.setup(m)
			for _, key := range keys {
				m.Update(key)
				_ = m.View()
				if m.leftCursor < 0 || m.rightCursor < 0 {
					t.Fatalf("key %q left=%d right=%d, want non-negative cursors", key.String(), m.leftCursor, m.rightCursor)
				}
			}
		})
	}
}

func TestGroupSearchAcceptsPasteIMEAndRuneBackspace(t *testing.T) {
	m := newGroupsModel(context.Background(), nil)
	m.searching = true
	m.Update(tea.PasteMsg{Content: "東京"})
	if got, want := m.search, "東京"; got != want {
		t.Fatalf("paste search = %q, want %q", got, want)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	if got, want := m.search, "東"; got != want {
		t.Fatalf("backspace search = %q, want %q", got, want)
	}

	app := newAppForTest(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	app.active = tabGroups
	app.groups.searching = true
	_, cmd := app.Update(tea.PasteMsg{Content: "q"})
	if cmd != nil {
		if _, quit := cmd().(tea.QuitMsg); quit {
			t.Fatal("pasted q quit the app instead of becoming search text")
		}
	}
	if got := app.groups.search; got != "q" {
		t.Fatalf("pasted shortcut search = %q, want q", got)
	}
}

func TestRenderedGroupDelayUsesGroupName(t *testing.T) {
	m := newGroupsModel(context.Background(), nil)
	m.width, m.height = 80, 24
	m.rows = []groupRow{{name: "Alpha", now: "node", typ: "Selector"}}
	m.all = map[string]api.Proxy{"Alpha": {Name: "Alpha", Type: "Selector", Now: "node"}}
	m.delay["Alpha"] = 42
	m.delay["node"] = 7

	if got := m.View(); !strings.Contains(got, "42ms") {
		t.Fatalf("View() = %q, want group delay keyed by Alpha", got)
	}
}

func TestGroupsHiddenToggleAndFixedIndicator(t *testing.T) {
	m := newGroupsModel(context.Background(), nil)
	m.width, m.height = 100, 24
	m.ingest(
		map[string]api.Proxy{"n1": {Name: "n1", Type: "AnyTLS"}},
		[]api.Proxy{
			{Name: "Auto", Type: "URLTest", Now: "n1", Fixed: "n1", All: []string{"n1"}},
			{Name: "Secret", Type: "Selector", Now: "n1", Hidden: true, All: []string{"n1"}},
		},
	)
	if rows := m.visibleRows(); len(rows) != 1 || rows[0].name != "Auto" {
		t.Fatalf("visibleRows() = %#v, want hidden group omitted", rows)
	}
	if view := m.View(); !strings.Contains(view, "(fixed, u unfix)") || !strings.Contains(view, "H to show") {
		t.Fatalf("View() missing fixed or hidden indicator: %q", view)
	}
	m.Update(tea.KeyPressMsg{Code: 'H', Text: "H"})
	if rows := m.visibleRows(); len(rows) != 2 {
		t.Fatalf("visibleRows() after H = %#v, want 2", rows)
	}
}

func newGroupsTestModel(t *testing.T, handler http.Handler) *groupsModel {
	t.Helper()
	server := httptest.NewServer(handler)
	client, err := api.New(server.URL, "")
	if err != nil {
		server.Close()
		t.Fatal(err)
	}
	t.Cleanup(server.Close)
	return newGroupsModel(context.Background(), client)
}
