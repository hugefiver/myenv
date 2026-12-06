package ui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	tea "charm.land/bubbletea/v2"

	"mihomotui/api"
)

func TestProxyDelayUsesRawNameWithSanitizedDisplay(t *testing.T) {
	rawName := "Node\x1b]0;hidden\x07-ID"
	var target string
	m := newProxiesTestModel(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		target = r.URL.EscapedPath()
		_, _ = w.Write([]byte(`{"delay":17}`))
	}))
	m.width, m.height = 80, 20
	m.ingest(map[string]api.Proxy{
		rawName: {Name: rawName, Type: "Shadowsocks"},
	}, nil)
	if view := m.View(); strings.Contains(view, "hidden") || strings.Contains(view, "\x1b]") {
		t.Fatalf("proxy view is not sanitized: %q", view)
	}

	cmd, _, _ := m.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})
	if cmd == nil {
		t.Fatal("delay test returned nil command")
	}
	m.Update(cmd())
	want := "/proxies/" + url.PathEscape(rawName) + "/delay"
	if target != want {
		t.Fatalf("delay target = %q, want raw proxy path %q", target, want)
	}
}

func TestProxiesLoadExcludesNamesReportedByGroup(t *testing.T) {
	var groupCalls atomic.Int32
	m := newProxiesTestModel(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/proxies":
			_, _ = w.Write([]byte(`{"proxies":{"Relay":{"name":"Relay","type":"Shadowsocks"},"leaf":{"name":"leaf","type":"Shadowsocks"}}}`))
		case "/group":
			groupCalls.Add(1)
			_, _ = w.Write([]byte(`{"proxies":[{"name":"Relay","type":"FutureGroup"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))

	msg := m.load()()
	m.Update(msg)
	if got := groupCalls.Load(); got != 1 {
		t.Fatalf("/group calls = %d, want 1", got)
	}
	if len(m.rows) != 1 || m.rows[0].name != "leaf" {
		t.Fatalf("leaf rows = %#v, want only leaf", m.rows)
	}
}

func TestProxiesLoadMergesProvidersTestsViaHealthcheckAndUpdates(t *testing.T) {
	var healthcheckURI string
	var providerUpdated atomic.Int32
	m := newProxiesTestModel(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/proxies":
			_, _ = w.Write([]byte(`{"proxies":{"DNS":{"name":"DNS","type":"Dns"},"PASS":{"name":"PASS","type":"PassRule"},"REMATCH":{"name":"REMATCH","type":"Rematch"}}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/group":
			_, _ = w.Write([]byte(`{"proxies":[]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/providers/proxies":
			_, _ = w.Write([]byte(`{"providers":{"sub":{"name":"sub","type":"Proxy","vehicleType":"HTTP","testUrl":"https://cp.cloudflare.com","expectedStatus":"204","proxies":[{"name":"hk-1","type":"AnyTLS"}]}}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/providers/proxies/sub/hk-1/healthcheck":
			healthcheckURI = r.URL.RequestURI()
			_, _ = w.Write([]byte(`{"delay":28}`))
		case r.Method == http.MethodPut && r.URL.Path == "/providers/proxies/sub":
			providerUpdated.Add(1)
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	m.width, m.height = 80, 20

	m.Update(m.load()())
	if len(m.rows) != 1 || m.rows[0].name != "hk-1" || m.rows[0].provider != "sub" {
		t.Fatalf("rows = %#v, want single provider node hk-1 from sub", m.rows)
	}

	delayCmd, _, _ := m.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})
	if delayCmd == nil {
		t.Fatal("d returned nil command")
	}
	m.Update(delayCmd())
	if !strings.Contains(healthcheckURI, "/providers/proxies/sub/hk-1/healthcheck") || !strings.Contains(healthcheckURI, "expected=204") {
		t.Fatalf("healthcheck URI = %q", healthcheckURI)
	}
	if m.rows[0].delay != 28 {
		t.Fatalf("provider node delay = %d, want 28", m.rows[0].delay)
	}

	updateCmd, _, _ := m.Update(tea.KeyPressMsg{Code: 'u', Text: "u"})
	if updateCmd == nil {
		t.Fatal("u returned nil command")
	}
	m.Update(updateCmd())
	if got := providerUpdated.Load(); got != 1 {
		t.Fatalf("provider update calls = %d, want 1", got)
	}
}

func newProxiesTestModel(t *testing.T, handler http.Handler) *proxiesModel {
	t.Helper()
	server := httptest.NewServer(handler)
	client, err := api.New(server.URL, "")
	if err != nil {
		server.Close()
		t.Fatal(err)
	}
	t.Cleanup(server.Close)
	return newProxiesModel(context.Background(), client)
}
