package api

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRulesProvidersDNSAndTunConfigEndpoints(t *testing.T) {
	var patched []string
	var updatedProvider string
	var dnsQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/rules":
			_, _ = w.Write([]byte(`{"rules":[{"type":"DOMAIN-SUFFIX","payload":"github.com","proxy":"PROXY","size":0}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/providers/rules":
			_, _ = w.Write([]byte(`{"providers":{"ads":{"name":"ads","type":"Rule","vehicleType":"HTTP","behavior":"domain","ruleCount":120,"updatedAt":"2026-12-07T00:00:00Z"}}}`))
		case r.Method == http.MethodPut && r.URL.Path == "/providers/rules/ads":
			updatedProvider = "ads"
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/dns/query":
			dnsQuery = r.URL.RawQuery
			_, _ = w.Write([]byte(`{"Status":0,"Answer":[{"name":"github.com.","type":1,"TTL":60,"data":"140.82.114.4"}]}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/configs":
			buf := make([]byte, 256)
			n, _ := r.Body.Read(buf)
			patched = append(patched, string(buf[:n]))
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/memory":
			_, _ = w.Write([]byte("{\"inuse\":33554432,\"oslimit\":0}\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cli, err := New(srv.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	rules, err := cli.Rules(ctx)
	if err != nil || len(rules) != 1 || rules[0].Payload != "github.com" {
		t.Fatalf("Rules() = %+v, %v", rules, err)
	}
	provs, err := cli.RuleProviders(ctx)
	if err != nil || provs["ads"].RuleCount != 120 {
		t.Fatalf("RuleProviders() = %+v, %v", provs, err)
	}
	if err := cli.UpdateRuleProvider(ctx, "ads"); err != nil || updatedProvider != "ads" {
		t.Fatalf("UpdateRuleProvider() = %q, %v", updatedProvider, err)
	}
	dnsResp, err := cli.DNSQuery(ctx, "github.com", "a")
	if err != nil || len(dnsResp.Answer) != 1 || dnsResp.Answer[0].Data != "140.82.114.4" || !strings.Contains(dnsQuery, "type=A") {
		t.Fatalf("DNSQuery() = %+v, query=%q, err=%v", dnsResp, dnsQuery, err)
	}
	if err := cli.SetTunStack(ctx, "system"); err != nil {
		t.Fatalf("SetTunStack() = %v", err)
	}
	if err := cli.SetUnifiedDelay(ctx, true); err != nil {
		t.Fatalf("SetUnifiedDelay() = %v", err)
	}
	joinedPatch := strings.Join(patched, "\n")
	if !strings.Contains(joinedPatch, `"stack":"system"`) || !strings.Contains(joinedPatch, `"unified-delay":true`) {
		t.Fatalf("patched bodies = %q", joinedPatch)
	}

	memCh := make(chan Memory, 1)
	_ = cli.StreamMemory(ctx, memCh)
	select {
	case m := <-memCh:
		if m.Inuse != 33554432 {
			t.Fatalf("StreamMemory() = %+v", m)
		}
	default:
		t.Fatal("StreamMemory() delivered no sample")
	}
}

func TestParseSubscriptionUserinfoAndDownloadHeader(t *testing.T) {
	info := ParseSubscriptionUserinfo("upload=1024; download=2048; total=1048576; expire=1799999999")
	if info == nil || info.Upload != 1024 || info.Download != 2048 || info.Total != 1048576 || info.Expire != 1799999999 {
		t.Fatalf("ParseSubscriptionUserinfo() = %+v", info)
	}
	if ParseSubscriptionUserinfo("invalid-header") != nil {
		t.Fatal("expected nil for invalid header")
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Subscription-Userinfo", "upload=10; download=20; total=100; expire=1800000000")
		_, _ = w.Write([]byte("port: 7890\n"))
	}))
	defer srv.Close()

	cli, err := New(srv.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	_, _, gotInfo, err := cli.DownloadProfileWithInfo(context.Background(), srv.URL+"/sub.yaml")
	if err != nil || gotInfo == nil || gotInfo.Total != 100 || gotInfo.Download != 20 {
		t.Fatalf("DownloadProfileWithInfo() = %+v, %v", gotInfo, err)
	}
}

func TestUnixSocketClient(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix domain socket test runs on unix")
	}
	sockPath := filepath.Join(t.TempDir(), "mihomo.sock")
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/version" {
			_, _ = w.Write([]byte(`{"meta":true,"version":"v1.19.34"}`))
			return
		}
		http.NotFound(w, r)
	})}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

	cli, err := New("unix://"+sockPath, "")
	if err != nil {
		t.Fatal(err)
	}
	ver, err := cli.Version(context.Background())
	if err != nil || !ver.Meta || ver.Version != "v1.19.34" {
		t.Fatalf("unix Version() = %+v, %v", ver, err)
	}
}
