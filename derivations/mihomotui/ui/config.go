package ui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"mihomotui/api"
	"mihomotui/internal/termtext"
)

type configLoadedMsg struct {
	RequestID requestID
	Target    string
	Config    *api.Config
	Silent    bool
	Err       error
}

type configChangedMsg struct {
	RequestID requestID
	Target    string
	What      string
	Err       error
}

type configModel struct {
	ctx              context.Context
	cli              *api.Client
	loadRequests     requestTracker
	mutationRequests requestTracker
	cfg              *api.Config
	version          *api.VersionInfo
	dns              dnsQueryState
	width            int
	height           int
}

const configLoadTarget = "config"

func newConfigModel(ctx context.Context, cli *api.Client) *configModel {
	return &configModel{ctx: ctx, cli: cli, dns: newDNSQueryState()}
}

func (m *configModel) setVersion(v *api.VersionInfo) {
	m.version = v
}

func (m *configModel) helpMode() string {
	if m.dns.open {
		return "dns"
	}
	return ""
}

func (m *configModel) modalActive() bool {
	return m.dns.open
}

func (m *configModel) load() tea.Cmd {
	return m.loadWithSilent(false)
}

func (m *configModel) loadSilent() tea.Cmd {
	return m.loadWithSilent(true)
}

func (m *configModel) loadWithSilent(silent bool) tea.Cmd {
	id := m.loadRequests.Begin(configLoadTarget)
	cli := m.cli
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(m.ctx, reqTimeout)
		defer cancel()
		c, err := cli.Configs(ctx)
		return configLoadedMsg{RequestID: id, Target: configLoadTarget, Config: c, Silent: silent, Err: err}
	}
}

func (m *configModel) cycleMode() tea.Cmd {
	if m.cfg == nil {
		return m.load()
	}
	next := nextMode(m.cfg.Mode)
	id := m.mutationRequests.Begin("mode")
	cli := m.cli
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(m.ctx, reqTimeout)
		defer cancel()
		err := cli.SetMode(ctx, next)
		return configChangedMsg{RequestID: id, Target: "mode", What: "mode=" + next, Err: err}
	}
}

func nextMode(m string) string {
	switch strings.ToLower(m) {
	case "rule":
		return "global"
	case "global":
		return "direct"
	default:
		return "rule"
	}
}

func nextTunStack(stack string) string {
	switch strings.ToLower(stack) {
	case "mixed":
		return "system"
	case "system":
		return "gvisor"
	default:
		return "mixed"
	}
}

func (m *configModel) toggleTun() tea.Cmd {
	if m.cfg == nil {
		return m.load()
	}
	next := !m.cfg.Tun.Enable
	id := m.mutationRequests.Begin("tun")
	cli := m.cli
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(m.ctx, reqTimeout)
		defer cancel()
		err := cli.SetTun(ctx, next)
		return configChangedMsg{RequestID: id, Target: "tun", What: "tun=" + boolStr(next), Err: err}
	}
}

func (m *configModel) cycleTunStack() tea.Cmd {
	if m.cfg == nil {
		return m.load()
	}
	next := nextTunStack(m.cfg.Tun.Stack)
	return m.toggleBool("tun-stack", "tun.stack="+next, func(ctx context.Context, cli *api.Client) error {
		return cli.SetTunStack(ctx, next)
	})
}

func (m *configModel) toggleBool(target, what string, apply func(context.Context, *api.Client) error) tea.Cmd {
	if m.cfg == nil {
		return m.load()
	}
	id := m.mutationRequests.Begin(target)
	cli := m.cli
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(m.ctx, reqTimeout)
		defer cancel()
		err := apply(ctx, cli)
		return configChangedMsg{RequestID: id, Target: target, What: what, Err: err}
	}
}

func (m *configModel) cycleLogLevel() tea.Cmd {
	if m.cfg == nil {
		return m.load()
	}
	next := nextConfigLogLevel(m.cfg.LogLevel)
	return m.toggleBool("log-level", "log-level="+next, func(ctx context.Context, cli *api.Client) error {
		return cli.SetLogLevel(ctx, next)
	})
}

func nextConfigLogLevel(level string) string {
	switch strings.ToLower(level) {
	case "debug":
		return "info"
	case "info":
		return "warning"
	case "warning":
		return "error"
	case "error":
		return "silent"
	default:
		return "debug"
	}
}

func (m *configModel) runAction(target, what string, timeoutMultiplier int, apply func(context.Context, *api.Client) error) tea.Cmd {
	id := m.mutationRequests.Begin(target)
	cli := m.cli
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(m.ctx, time.Duration(timeoutMultiplier)*reqTimeout)
		defer cancel()
		err := apply(ctx, cli)
		return configChangedMsg{RequestID: id, Target: target, What: what, Err: err}
	}
}

func boolStr(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func (m *configModel) Update(msg tea.Msg) (tea.Cmd, string, bool) {
	switch v := msg.(type) {
	case configLoadedMsg:
		if !m.loadRequests.IsCurrent(v.RequestID, v.Target) {
			return nil, "", false
		}
		if v.Err != nil {
			return nil, "config: " + v.Err.Error(), true
		}
		m.cfg = v.Config
		if v.Silent {
			return nil, "", false
		}
		return nil, "config loaded", false
	case configChangedMsg:
		if !m.mutationRequests.IsCurrent(v.RequestID, v.Target) {
			return nil, "", false
		}
		if v.Err != nil {
			return nil, v.What + " failed: " + v.Err.Error(), true
		}
		return m.load(), v.What + " ok", false
	case dnsQueryMsg:
		status, isErr := m.dns.handleResult(v)
		return nil, status, isErr
	case tea.PasteMsg:
		m.dns.handlePaste(v)
		return nil, "", false
	case tea.KeyPressMsg:
		if m.dns.open {
			return m.dns.handleKey(m.ctx, m.cli, v)
		}
		switch v.String() {
		case "m":
			return m.cycleMode(), "switching mode", false
		case "t":
			return m.toggleTun(), "toggling tun", false
		case "k":
			return m.cycleTunStack(), "switching tun stack", false
		case "u":
			if m.cfg == nil {
				return m.load(), "refreshing config", false
			}
			next := !m.cfg.UnifiedDelay
			return m.toggleBool("unified-delay", "unified-delay="+boolStr(next), func(ctx context.Context, cli *api.Client) error {
				return cli.SetUnifiedDelay(ctx, next)
			}), "toggling unified-delay", false
		case "i":
			if m.cfg == nil {
				return m.load(), "refreshing config", false
			}
			next := !m.cfg.IPv6
			return m.toggleBool("ipv6", "ipv6="+boolStr(next), func(ctx context.Context, cli *api.Client) error {
				return cli.SetIPv6(ctx, next)
			}), "toggling ipv6", false
		case "a":
			if m.cfg == nil {
				return m.load(), "refreshing config", false
			}
			next := !m.cfg.AllowLan
			return m.toggleBool("allow-lan", "allow-lan="+boolStr(next), func(ctx context.Context, cli *api.Client) error {
				return cli.SetAllowLan(ctx, next)
			}), "toggling allow-lan", false
		case "s":
			if m.cfg == nil {
				return m.load(), "refreshing config", false
			}
			next := !m.cfg.Sniffing
			return m.toggleBool("sniffing", "sniffing="+boolStr(next), func(ctx context.Context, cli *api.Client) error {
				return cli.SetSniffing(ctx, next)
			}), "toggling sniffing", false
		case "c":
			if m.cfg == nil {
				return m.load(), "refreshing config", false
			}
			next := !m.cfg.TCPConcurrent
			return m.toggleBool("tcp-concurrent", "tcp-concurrent="+boolStr(next), func(ctx context.Context, cli *api.Client) error {
				return cli.SetTCPConcurrent(ctx, next)
			}), "toggling tcp-concurrent", false
		case "l":
			return m.cycleLogLevel(), "switching log-level", false
		case "f":
			return m.runAction("fakeip", "flush fakeip", 2, func(ctx context.Context, cli *api.Client) error {
				return cli.FlushFakeIP(ctx)
			}), "flushing fakeip cache", false
		case "d":
			return m.runAction("dns", "flush dns", 2, func(ctx context.Context, cli *api.Client) error {
				return cli.FlushDNS(ctx)
			}), "flushing dns cache", false
		case "D":
			m.dns.startOpen()
			return nil, "dns query: enter domain", false
		case "g":
			return m.runAction("geo", "update geo", 20, func(ctx context.Context, cli *api.Client) error {
				return cli.UpdateGeo(ctx)
			}), "updating geo databases", false
		case "r":
			return m.load(), "refreshing config", false
		}
	}
	return nil, "", false
}

func (m *configModel) View() string {
	if m.dns.open {
		return m.dns.render(m.width)
	}
	var b strings.Builder
	title := []textSegment{segment(stTitle, "Config")}
	if m.version != nil && m.version.Version != "" {
		ver := termtext.SingleLine(m.version.Version)
		if m.version.Meta {
			ver = "mihomo " + ver
		}
		title = append(title, segment(stCyan, "  "+ver))
	}
	b.WriteString(renderTextLine(m.width, title...) + "\n\n")
	if m.cfg == nil {
		b.WriteString(renderTextLine(m.width, segment(stMuted, "loading...")))
		return b.String()
	}
	b.WriteString(renderTextLine(m.width,
		segment(stBase, "mode           "),
		segment(stOK, m.cfg.Mode),
		segment(stMuted, "   (m to cycle)"),
	) + "\n")
	tun := []textSegment{segment(stBase, "tun            "), segment(stOK, boolStr(m.cfg.Tun.Enable))}
	if m.cfg.Tun.Stack != "" {
		tun = append(tun, segment(stMuted, " stack="), segment(stCyan, m.cfg.Tun.Stack))
	}
	if m.cfg.Tun.Device != "" {
		tun = append(tun, segment(stMuted, " dev="+m.cfg.Tun.Device))
	}
	if m.cfg.Tun.AutoRedirect {
		tun = append(tun, segment(stMuted, " auto-redirect"))
	}
	tun = append(tun, segment(stMuted, "   (t toggle, k stack)"))
	b.WriteString(renderTextLine(m.width, tun...) + "\n")
	b.WriteString(renderTextLine(m.width,
		segment(stBase, "log-level      "),
		segment(stPlain, m.cfg.LogLevel),
		segment(stMuted, "   (l to cycle)"),
	) + "\n")
	b.WriteString(renderTextLine(m.width,
		segment(stBase, "ports          "),
		segment(stMuted, "http="), segment(stPlain, intStr(m.cfg.Port)),
		segment(stMuted, "  socks="), segment(stPlain, intStr(m.cfg.SocksPort)),
		segment(stMuted, "  mixed="), segment(stPlain, intStr(m.cfg.MixedPort)),
	) + "\n")
	b.WriteString(renderTextLine(m.width,
		segment(stBase, "allow-lan      "),
		segment(stPlain, boolStr(m.cfg.AllowLan)),
		segment(stMuted, "   (a to toggle)"),
	) + "\n")
	b.WriteString(renderTextLine(m.width,
		segment(stBase, "ipv6           "),
		segment(stPlain, boolStr(m.cfg.IPv6)),
		segment(stMuted, "   (i to toggle)"),
	) + "\n")
	b.WriteString(renderTextLine(m.width,
		segment(stBase, "sniffing       "),
		segment(stPlain, boolStr(m.cfg.Sniffing)),
		segment(stMuted, "   (s to toggle)"),
	) + "\n")
	b.WriteString(renderTextLine(m.width,
		segment(stBase, "tcp-concurrent "),
		segment(stPlain, boolStr(m.cfg.TCPConcurrent)),
		segment(stMuted, "   (c to toggle)"),
	) + "\n")
	b.WriteString(renderTextLine(m.width,
		segment(stBase, "unified-delay  "),
		segment(stPlain, boolStr(m.cfg.UnifiedDelay)),
		segment(stMuted, "   (u to toggle)"),
	) + "\n")
	if m.cfg.FindProcessMode != "" || m.cfg.GeodataMode {
		extra := []textSegment{segment(stBase, "kernel         ")}
		if m.cfg.FindProcessMode != "" {
			extra = append(extra, segment(stMuted, "find-process="+m.cfg.FindProcessMode+"  "))
		}
		if m.cfg.GeodataMode {
			extra = append(extra, segment(stMuted, "geodata=on"))
		}
		b.WriteString(renderTextLine(m.width, extra...) + "\n")
	}
	b.WriteString("\n" + renderTextLine(m.width, segment(stMuted, "[f] flush fakeip  [d] flush dns  [D] dns query  [g] update geo  [r] refresh config")))
	return b.String()
}

func intStr(n int) string { return formatInt(n) }
