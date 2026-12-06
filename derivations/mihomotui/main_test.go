package main

import (
	"testing"
)

func TestParseClientFromArgsPrecedence(t *testing.T) {
	env := map[string]string{
		"MIHOMO_API":    "http://127.0.0.1:9091",
		"MIHOMO_SECRET": "env-secret",
	}
	getenv := func(k string) string { return env[k] }

	cli, err := parseClientFromArgs([]string{"-api", "http://127.0.0.1:9099", "-secret", "flag-secret"}, getenv)
	if err != nil {
		t.Fatalf("flag override failed: %v", err)
	}
	if cli.Secret != "flag-secret" {
		t.Fatalf("secret = %q, want flag-secret", cli.Secret)
	}

	sockCli, err := parseClientFromArgs([]string{"-socket", "/run/mihomo.sock"}, getenv)
	if err != nil {
		t.Fatalf("socket flag failed: %v", err)
	}
	if sockCli.Warning() != "" {
		t.Fatalf("unix socket client emitted plaintext warning: %q", sockCli.Warning())
	}

	unixURLCli, err := parseClientFromArgs([]string{"-api", "unix:///run/mihomo.sock"}, getenv)
	if err != nil {
		t.Fatalf("unix:// api failed: %v", err)
	}
	if unixURLCli.Warning() != "" {
		t.Fatalf("unix:// client emitted plaintext warning: %q", unixURLCli.Warning())
	}
}
