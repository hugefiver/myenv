package ui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"mihomotui/api"
	"mihomotui/internal/termtext"
	"mihomotui/profiles"
)

const reqTimeout = 3 * time.Second

type versionLoadedMsg struct {
	Version *api.VersionInfo
	Err     error
}

type App struct {
	ctx       context.Context
	cancel    context.CancelFunc
	cli       *api.Client
	bus       *messageBus
	warning   string
	active    tab
	width     int
	height    int
	status    string
	statusErr bool
	configErr string
	version   *api.VersionInfo

	groups   *groupsModel
	proxies  *proxiesModel
	conns    *connsModel
	rules    *rulesModel
	logs     *logsModel
	traffic  *trafficModel
	profiles *profilesModel
	config   *configModel
}

func NewApp(parent context.Context, cli *api.Client, store *profiles.Store) *App {
	ctx, cancel := context.WithCancel(parent)
	bus := newMessageBus()
	return &App{
		ctx:      ctx,
		cancel:   cancel,
		cli:      cli,
		bus:      bus,
		warning:  termtext.SingleLine(cli.Warning()),
		groups:   newGroupsModel(ctx, cli),
		proxies:  newProxiesModel(ctx, cli),
		conns:    newConnsModel(ctx, cli, bus),
		rules:    newRulesModel(ctx, cli),
		logs:     newLogsModel(ctx, cli, bus),
		traffic:  newTrafficModel(ctx, cli, bus),
		profiles: newProfilesModel(ctx, cli, store),
		config:   newConfigModel(ctx, cli),
	}
}

func (a *App) Close() {
	a.stopStreams()
	a.cancel()
}

func (a *App) send(m tea.Msg) {
	switch v := m.(type) {
	case connsSnapMsg:
		if v.err != nil || v.end {
			a.bus.SendControl(a.ctx, m)
			return
		}
		a.bus.SendLatest(streamConnections, v.generation, m)
	case logEntryMsg:
		if v.err != nil || v.end {
			a.bus.SendControl(a.ctx, m)
			return
		}
		a.bus.SendLog(v.generation, m)
	case trafficMsg:
		if v.err != nil || v.end {
			a.bus.SendControl(a.ctx, m)
			return
		}
		a.bus.SendLatest(streamTraffic, v.generation, m)
	case memoryMsg:
		a.bus.SendLatest(streamMemory, v.generation, m)
	default:
		a.bus.SendControl(a.ctx, m)
	}
}

func (a *App) waitBus() tea.Cmd {
	return func() tea.Msg {
		return a.bus.Wait(a.ctx)
	}
}

func (a *App) loadVersion() tea.Cmd {
	cli := a.cli
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(a.ctx, reqTimeout)
		defer cancel()
		v, err := cli.Version(ctx)
		return versionLoadedMsg{Version: v, Err: err}
	}
}

func (a *App) Init() tea.Cmd {
	return tea.Batch(
		a.groups.load(),
		a.config.load(),
		a.loadVersion(),
		a.waitBus(),
	)
}

func (a *App) switchTab(t tab) tea.Cmd {
	if a.active == t {
		return nil
	}
	switch a.active {
	case tabConns:
		a.conns.stop()
	case tabLogs:
		a.logs.stop()
	case tabTraffic:
		a.traffic.stop()
	}
	a.active = t
	switch t {
	case tabGroups:
		return a.groups.load()
	case tabProxies:
		return a.proxies.load()
	case tabConns:
		return a.conns.start(a.send)
	case tabRules:
		return a.rules.load()
	case tabLogs:
		return a.logs.start(a.send)
	case tabTraffic:
		return a.traffic.start(a.send)
	case tabProfiles:
		return a.profiles.load()
	case tabConfig:
		return a.config.load()
	}
	return nil
}

func (a *App) topBarSummary() string {
	var parts []string
	if a.config.cfg != nil && a.config.cfg.Mode != "" {
		parts = append(parts, strings.ToLower(termtext.SingleLine(a.config.cfg.Mode)))
	}
	if a.version != nil && a.version.Version != "" {
		v := termtext.SingleLine(a.version.Version)
		if a.version.Meta {
			v = "mihomo " + v
		}
		parts = append(parts, v)
	}
	return strings.Join(parts, " | ")
}

func (a *App) activeHelpMode() string {
	switch a.active {
	case tabGroups:
		return a.groups.helpMode()
	case tabProxies:
		return a.proxies.helpMode()
	case tabConns:
		return a.conns.helpMode()
	case tabRules:
		return a.rules.helpMode()
	case tabLogs:
		return a.logs.helpMode()
	case tabProfiles:
		return a.profiles.helpMode()
	case tabConfig:
		return a.config.helpMode()
	}
	return ""
}

func (a *App) layoutDims() (width, bodyHeight, innerW, innerH int) {
	width = a.width
	if width < 1 {
		width = 1
	}
	const chromeLines = 3 // top tab bar + status bar + help bar
	bodyHeight = a.height - chromeLines
	if bodyHeight < 1 {
		bodyHeight = 1
	}
	innerW = width - stFrame.GetHorizontalFrameSize()
	if innerW < 1 {
		innerW = 1
	}
	innerH = bodyHeight - stFrame.GetVerticalFrameSize()
	if innerH < 1 {
		innerH = 1
	}
	return width, bodyHeight, innerW, innerH
}

func (a *App) bodyDims() (int, int) {
	_, _, innerW, innerH := a.layoutDims()
	return innerW, innerH
}

func (a *App) View() tea.View {
	v := tea.NewView(a.renderView())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

func (a *App) renderView() string {
	if a.width <= 0 {
		return "loading..."
	}
	width, bodyHeight, innerW, innerH := a.layoutDims()
	top := renderTabs(a.active, width, a.topBarSummary())
	help := renderHelp(width, helpFor(a.active, a.activeHelpMode()))
	statusText, statusErr := a.statusLine()
	status := renderStatus(width, statusText, statusErr)

	a.groups.width, a.groups.height = innerW, innerH
	a.proxies.width, a.proxies.height = innerW, innerH
	a.conns.width, a.conns.height = innerW, innerH
	a.rules.width, a.rules.height = innerW, innerH
	a.logs.width, a.logs.height = innerW, innerH
	a.traffic.width, a.traffic.height = innerW, innerH
	a.profiles.width, a.profiles.height = innerW, innerH
	a.config.width, a.config.height = innerW, innerH

	var body string
	switch a.active {
	case tabGroups:
		body = a.groups.View()
	case tabProxies:
		body = a.proxies.View()
	case tabConns:
		body = a.conns.View()
	case tabRules:
		body = a.rules.View()
	case tabLogs:
		body = a.logs.View()
	case tabTraffic:
		body = a.traffic.View()
	case tabProfiles:
		body = a.profiles.View()
	case tabConfig:
		body = a.config.View()
	}

	if a.height > 0 && a.height < 4 {
		return fitLines(strings.Join([]string{top, status, help}, "\n"), a.height)
	}
	var bodyBox string
	if bodyHeight < stFrame.GetVerticalFrameSize()+1 || width <= stFrame.GetHorizontalFrameSize() {
		bodyBox = lipgloss.NewStyle().Width(width).Height(bodyHeight).MaxWidth(width).MaxHeight(bodyHeight).Render(fitLines(body, bodyHeight))
	} else {
		bodyBox = stFrame.Width(width).Height(bodyHeight).MaxWidth(width).MaxHeight(bodyHeight).Render(fitLines(body, innerH))
	}
	return strings.Join([]string{top, bodyBox, status, help}, "\n")
}
