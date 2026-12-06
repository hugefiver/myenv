package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"

	"mihomotui/api"
	"mihomotui/profiles"
	"mihomotui/ui"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func parseClientFromArgs(args []string, getenv func(string) string) (*api.Client, error) {
	fs := flag.NewFlagSet("mihomotui", flag.ContinueOnError)
	apiFlag := fs.String("api", "", "Mihomo controller API URL (overrides MIHOMO_API)")
	secretFlag := fs.String("secret", "", "Mihomo controller secret (overrides MIHOMO_SECRET)")
	socketFlag := fs.String("socket", "", "Mihomo controller unix socket path (overrides MIHOMO_SOCKET)")
	if err := fs.Parse(args); err != nil {
		return nil, err
	}

	secret := strings.TrimSpace(*secretFlag)
	if secret == "" {
		secret = getenv("MIHOMO_SECRET")
	}

	socket := strings.TrimSpace(*socketFlag)
	if socket == "" && strings.TrimSpace(*apiFlag) == "" {
		socket = strings.TrimSpace(getenv("MIHOMO_SOCKET"))
	}
	if socket != "" {
		return api.NewUnix(socket, secret)
	}

	base := strings.TrimSpace(*apiFlag)
	if base == "" {
		base = strings.TrimSpace(getenv("MIHOMO_API"))
	}
	if base == "" {
		base = "http://127.0.0.1:9090"
	}
	return api.New(base, secret)
}

func run(args []string) error {
	client, err := parseClientFromArgs(args, os.Getenv)
	if err != nil {
		return fmt.Errorf("configure Mihomo API: %w", err)
	}
	dataDir, err := profiles.ResolveDataDir()
	if err != nil {
		return fmt.Errorf("resolve profile data directory: %w", err)
	}
	store, err := profiles.Open(dataDir, client)
	if err != nil {
		return fmt.Errorf("open profile store: %w", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	app := ui.NewApp(ctx, client, store)
	defer app.Close()
	p := tea.NewProgram(app)
	if _, err := p.Run(); err != nil {
		return fmt.Errorf("run UI: %w", err)
	}
	return nil
}
