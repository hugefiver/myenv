package ui

import (
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"mihomotui/internal/termtext"
	"mihomotui/profiles"
)

type settingFieldKind uint8

const (
	settingBool settingFieldKind = iota
	settingEnum
	settingString
	settingInt
	settingList
)

type settingField struct {
	section string
	label   string
	kind    settingFieldKind
	options []string
	hint    string
	get     func(*profiles.SettingsPatch) (string, bool)
	set     func(*profiles.SettingsPatch, string) error
	clear   func(*profiles.SettingsPatch)
}

func ensureTun(p *profiles.SettingsPatch) *profiles.TunPatch {
	if p.Tun == nil {
		p.Tun = &profiles.TunPatch{}
	}
	return p.Tun
}

func ensureDNS(p *profiles.SettingsPatch) *profiles.DNSPatch {
	if p.DNS == nil {
		p.DNS = &profiles.DNSPatch{}
	}
	return p.DNS
}

func ensureSniffer(p *profiles.SettingsPatch) *profiles.SnifferPatch {
	if p.Sniffer == nil {
		p.Sniffer = &profiles.SnifferPatch{}
	}
	return p.Sniffer
}

func boolPtrGet(v *bool) (string, bool) {
	if v == nil {
		return "", false
	}
	return boolStr(*v), true
}

func parseBoolText(raw string) (*bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "on", "true", "1", "yes":
		b := true
		return &b, nil
	case "off", "false", "0", "no":
		b := false
		return &b, nil
	default:
		return nil, fmt.Errorf("invalid boolean %q", raw)
	}
}

func strPtrGet(v *string) (string, bool) {
	if v == nil {
		return "", false
	}
	return *v, true
}

func listGet(v []string) (string, bool) {
	if len(v) == 0 {
		return "", false
	}
	return strings.Join(v, ", "), true
}

func parseListText(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

var settingFields = []settingField{
	{
		section: "Core", label: "mode", kind: settingEnum, options: []string{"rule", "global", "direct"},
		get:   func(p *profiles.SettingsPatch) (string, bool) { return strPtrGet(p.Mode) },
		set:   func(p *profiles.SettingsPatch, v string) error { p.Mode = &v; return nil },
		clear: func(p *profiles.SettingsPatch) { p.Mode = nil },
	},
	{
		section: "Core", label: "log-level", kind: settingEnum, options: []string{"debug", "info", "warning", "error", "silent"},
		get:   func(p *profiles.SettingsPatch) (string, bool) { return strPtrGet(p.LogLevel) },
		set:   func(p *profiles.SettingsPatch, v string) error { p.LogLevel = &v; return nil },
		clear: func(p *profiles.SettingsPatch) { p.LogLevel = nil },
	},
	{
		section: "Core", label: "mixed-port", kind: settingInt, hint: "e.g. 7890",
		get: func(p *profiles.SettingsPatch) (string, bool) {
			if p.MixedPort == nil {
				return "", false
			}
			return strconv.Itoa(*p.MixedPort), true
		},
		set: func(p *profiles.SettingsPatch, v string) error {
			n, err := strconv.Atoi(strings.TrimSpace(v))
			if err != nil || n < 1 || n > 65535 {
				return fmt.Errorf("port must be 1-65535")
			}
			p.MixedPort = &n
			return nil
		},
		clear: func(p *profiles.SettingsPatch) { p.MixedPort = nil },
	},
	{
		section: "Core", label: "allow-lan", kind: settingBool,
		get: func(p *profiles.SettingsPatch) (string, bool) { return boolPtrGet(p.AllowLan) },
		set: func(p *profiles.SettingsPatch, v string) error {
			b, err := parseBoolText(v)
			if err == nil {
				p.AllowLan = b
			}
			return err
		},
		clear: func(p *profiles.SettingsPatch) { p.AllowLan = nil },
	},
	{
		section: "Core", label: "ipv6", kind: settingBool,
		get: func(p *profiles.SettingsPatch) (string, bool) { return boolPtrGet(p.IPv6) },
		set: func(p *profiles.SettingsPatch, v string) error {
			b, err := parseBoolText(v)
			if err == nil {
				p.IPv6 = b
			}
			return err
		},
		clear: func(p *profiles.SettingsPatch) { p.IPv6 = nil },
	},
	{
		section: "Core", label: "unified-delay", kind: settingBool,
		get: func(p *profiles.SettingsPatch) (string, bool) { return boolPtrGet(p.UnifiedDelay) },
		set: func(p *profiles.SettingsPatch, v string) error {
			b, err := parseBoolText(v)
			if err == nil {
				p.UnifiedDelay = b
			}
			return err
		},
		clear: func(p *profiles.SettingsPatch) { p.UnifiedDelay = nil },
	},
	{
		section: "Core", label: "tcp-concurrent", kind: settingBool,
		get: func(p *profiles.SettingsPatch) (string, bool) { return boolPtrGet(p.TCPConcurrent) },
		set: func(p *profiles.SettingsPatch, v string) error {
			b, err := parseBoolText(v)
			if err == nil {
				p.TCPConcurrent = b
			}
			return err
		},
		clear: func(p *profiles.SettingsPatch) { p.TCPConcurrent = nil },
	},
	{
		section: "Core", label: "find-process-mode", kind: settingEnum, options: []string{"strict", "always", "off"},
		get:   func(p *profiles.SettingsPatch) (string, bool) { return strPtrGet(p.FindProcessMode) },
		set:   func(p *profiles.SettingsPatch, v string) error { p.FindProcessMode = &v; return nil },
		clear: func(p *profiles.SettingsPatch) { p.FindProcessMode = nil },
	},
	{
		section: "Core", label: "external-controller", kind: settingString, hint: "e.g. 127.0.0.1:9090",
		get:   func(p *profiles.SettingsPatch) (string, bool) { return strPtrGet(p.ExternalController) },
		set:   func(p *profiles.SettingsPatch, v string) error { p.ExternalController = &v; return nil },
		clear: func(p *profiles.SettingsPatch) { p.ExternalController = nil },
	},
	{
		section: "TUN", label: "tun.enable", kind: settingBool,
		get: func(p *profiles.SettingsPatch) (string, bool) {
			if p.Tun == nil {
				return "", false
			}
			return boolPtrGet(p.Tun.Enable)
		},
		set: func(p *profiles.SettingsPatch, v string) error {
			b, err := parseBoolText(v)
			if err == nil {
				ensureTun(p).Enable = b
			}
			return err
		},
		clear: func(p *profiles.SettingsPatch) {
			if p.Tun != nil {
				p.Tun.Enable = nil
			}
		},
	},
	{
		section: "TUN", label: "tun.stack", kind: settingEnum, options: []string{"mixed", "system", "gvisor"},
		get: func(p *profiles.SettingsPatch) (string, bool) {
			if p.Tun == nil {
				return "", false
			}
			return strPtrGet(p.Tun.Stack)
		},
		set: func(p *profiles.SettingsPatch, v string) error { ensureTun(p).Stack = &v; return nil },
		clear: func(p *profiles.SettingsPatch) {
			if p.Tun != nil {
				p.Tun.Stack = nil
			}
		},
	},
	{
		section: "TUN", label: "tun.device", kind: settingString, hint: "e.g. Mihomo",
		get: func(p *profiles.SettingsPatch) (string, bool) {
			if p.Tun == nil {
				return "", false
			}
			return strPtrGet(p.Tun.Device)
		},
		set: func(p *profiles.SettingsPatch, v string) error { ensureTun(p).Device = &v; return nil },
		clear: func(p *profiles.SettingsPatch) {
			if p.Tun != nil {
				p.Tun.Device = nil
			}
		},
	},
	{
		section: "TUN", label: "tun.auto-route", kind: settingBool,
		get: func(p *profiles.SettingsPatch) (string, bool) {
			if p.Tun == nil {
				return "", false
			}
			return boolPtrGet(p.Tun.AutoRoute)
		},
		set: func(p *profiles.SettingsPatch, v string) error {
			b, err := parseBoolText(v)
			if err == nil {
				ensureTun(p).AutoRoute = b
			}
			return err
		},
		clear: func(p *profiles.SettingsPatch) {
			if p.Tun != nil {
				p.Tun.AutoRoute = nil
			}
		},
	},
	{
		section: "TUN", label: "tun.auto-redirect", kind: settingBool,
		get: func(p *profiles.SettingsPatch) (string, bool) {
			if p.Tun == nil {
				return "", false
			}
			return boolPtrGet(p.Tun.AutoRedirect)
		},
		set: func(p *profiles.SettingsPatch, v string) error {
			b, err := parseBoolText(v)
			if err == nil {
				ensureTun(p).AutoRedirect = b
			}
			return err
		},
		clear: func(p *profiles.SettingsPatch) {
			if p.Tun != nil {
				p.Tun.AutoRedirect = nil
			}
		},
	},
	{
		section: "TUN", label: "tun.auto-detect-interface", kind: settingBool,
		get: func(p *profiles.SettingsPatch) (string, bool) {
			if p.Tun == nil {
				return "", false
			}
			return boolPtrGet(p.Tun.AutoDetectInterface)
		},
		set: func(p *profiles.SettingsPatch, v string) error {
			b, err := parseBoolText(v)
			if err == nil {
				ensureTun(p).AutoDetectInterface = b
			}
			return err
		},
		clear: func(p *profiles.SettingsPatch) {
			if p.Tun != nil {
				p.Tun.AutoDetectInterface = nil
			}
		},
	},
	{
		section: "TUN", label: "tun.strict-route", kind: settingBool,
		get: func(p *profiles.SettingsPatch) (string, bool) {
			if p.Tun == nil {
				return "", false
			}
			return boolPtrGet(p.Tun.StrictRoute)
		},
		set: func(p *profiles.SettingsPatch, v string) error {
			b, err := parseBoolText(v)
			if err == nil {
				ensureTun(p).StrictRoute = b
			}
			return err
		},
		clear: func(p *profiles.SettingsPatch) {
			if p.Tun != nil {
				p.Tun.StrictRoute = nil
			}
		},
	},
	{
		section: "TUN", label: "tun.dns-hijack", kind: settingList, hint: "comma-separated, e.g. any:53, tcp://any:53",
		get: func(p *profiles.SettingsPatch) (string, bool) {
			if p.Tun == nil {
				return "", false
			}
			return listGet(p.Tun.DNSHijack)
		},
		set: func(p *profiles.SettingsPatch, v string) error {
			ensureTun(p).DNSHijack = parseListText(v)
			return nil
		},
		clear: func(p *profiles.SettingsPatch) {
			if p.Tun != nil {
				p.Tun.DNSHijack = nil
			}
		},
	},
	{
		section: "DNS", label: "dns.enable", kind: settingBool,
		get: func(p *profiles.SettingsPatch) (string, bool) {
			if p.DNS == nil {
				return "", false
			}
			return boolPtrGet(p.DNS.Enable)
		},
		set: func(p *profiles.SettingsPatch, v string) error {
			b, err := parseBoolText(v)
			if err == nil {
				ensureDNS(p).Enable = b
			}
			return err
		},
		clear: func(p *profiles.SettingsPatch) {
			if p.DNS != nil {
				p.DNS.Enable = nil
			}
		},
	},
	{
		section: "DNS", label: "dns.ipv6", kind: settingBool,
		get: func(p *profiles.SettingsPatch) (string, bool) {
			if p.DNS == nil {
				return "", false
			}
			return boolPtrGet(p.DNS.IPv6)
		},
		set: func(p *profiles.SettingsPatch, v string) error {
			b, err := parseBoolText(v)
			if err == nil {
				ensureDNS(p).IPv6 = b
			}
			return err
		},
		clear: func(p *profiles.SettingsPatch) {
			if p.DNS != nil {
				p.DNS.IPv6 = nil
			}
		},
	},
	{
		section: "DNS", label: "dns.enhanced-mode", kind: settingEnum, options: []string{"fake-ip", "redir-host"},
		get: func(p *profiles.SettingsPatch) (string, bool) {
			if p.DNS == nil {
				return "", false
			}
			return strPtrGet(p.DNS.EnhancedMode)
		},
		set: func(p *profiles.SettingsPatch, v string) error { ensureDNS(p).EnhancedMode = &v; return nil },
		clear: func(p *profiles.SettingsPatch) {
			if p.DNS != nil {
				p.DNS.EnhancedMode = nil
			}
		},
	},
	{
		section: "DNS", label: "dns.listen", kind: settingString, hint: "e.g. 0.0.0.0:1053",
		get: func(p *profiles.SettingsPatch) (string, bool) {
			if p.DNS == nil {
				return "", false
			}
			return strPtrGet(p.DNS.Listen)
		},
		set: func(p *profiles.SettingsPatch, v string) error { ensureDNS(p).Listen = &v; return nil },
		clear: func(p *profiles.SettingsPatch) {
			if p.DNS != nil {
				p.DNS.Listen = nil
			}
		},
	},
	{
		section: "DNS", label: "dns.fake-ip-range", kind: settingString, hint: "e.g. 198.18.0.1/16",
		get: func(p *profiles.SettingsPatch) (string, bool) {
			if p.DNS == nil {
				return "", false
			}
			return strPtrGet(p.DNS.FakeIPRange)
		},
		set: func(p *profiles.SettingsPatch, v string) error { ensureDNS(p).FakeIPRange = &v; return nil },
		clear: func(p *profiles.SettingsPatch) {
			if p.DNS != nil {
				p.DNS.FakeIPRange = nil
			}
		},
	},
	{
		section: "DNS", label: "dns.default-nameserver", kind: settingList, hint: "comma-separated, e.g. 223.5.5.5, 119.29.29.29",
		get: func(p *profiles.SettingsPatch) (string, bool) {
			if p.DNS == nil {
				return "", false
			}
			return listGet(p.DNS.DefaultNameserver)
		},
		set: func(p *profiles.SettingsPatch, v string) error {
			ensureDNS(p).DefaultNameserver = parseListText(v)
			return nil
		},
		clear: func(p *profiles.SettingsPatch) {
			if p.DNS != nil {
				p.DNS.DefaultNameserver = nil
			}
		},
	},
	{
		section: "DNS", label: "dns.nameserver", kind: settingList, hint: "comma-separated, e.g. https://doh.pub/dns-query",
		get: func(p *profiles.SettingsPatch) (string, bool) {
			if p.DNS == nil {
				return "", false
			}
			return listGet(p.DNS.Nameserver)
		},
		set: func(p *profiles.SettingsPatch, v string) error {
			ensureDNS(p).Nameserver = parseListText(v)
			return nil
		},
		clear: func(p *profiles.SettingsPatch) {
			if p.DNS != nil {
				p.DNS.Nameserver = nil
			}
		},
	},
	{
		section: "DNS", label: "dns.fallback", kind: settingList, hint: "comma-separated, e.g. https://1.1.1.1/dns-query",
		get: func(p *profiles.SettingsPatch) (string, bool) {
			if p.DNS == nil {
				return "", false
			}
			return listGet(p.DNS.Fallback)
		},
		set: func(p *profiles.SettingsPatch, v string) error {
			ensureDNS(p).Fallback = parseListText(v)
			return nil
		},
		clear: func(p *profiles.SettingsPatch) {
			if p.DNS != nil {
				p.DNS.Fallback = nil
			}
		},
	},
	{
		section: "Sniffer", label: "sniffer.enable", kind: settingBool,
		get: func(p *profiles.SettingsPatch) (string, bool) {
			if p.Sniffer == nil {
				return "", false
			}
			return boolPtrGet(p.Sniffer.Enable)
		},
		set: func(p *profiles.SettingsPatch, v string) error {
			b, err := parseBoolText(v)
			if err == nil {
				ensureSniffer(p).Enable = b
			}
			return err
		},
		clear: func(p *profiles.SettingsPatch) {
			if p.Sniffer != nil {
				p.Sniffer.Enable = nil
			}
		},
	},
	{
		section: "Sniffer", label: "sniffer.force-dns-mapping", kind: settingBool,
		get: func(p *profiles.SettingsPatch) (string, bool) {
			if p.Sniffer == nil {
				return "", false
			}
			return boolPtrGet(p.Sniffer.ForceDNSMapping)
		},
		set: func(p *profiles.SettingsPatch, v string) error {
			b, err := parseBoolText(v)
			if err == nil {
				ensureSniffer(p).ForceDNSMapping = b
			}
			return err
		},
		clear: func(p *profiles.SettingsPatch) {
			if p.Sniffer != nil {
				p.Sniffer.ForceDNSMapping = nil
			}
		},
	},
	{
		section: "Sniffer", label: "sniffer.parse-pure-ip", kind: settingBool,
		get: func(p *profiles.SettingsPatch) (string, bool) {
			if p.Sniffer == nil {
				return "", false
			}
			return boolPtrGet(p.Sniffer.ParsePureIP)
		},
		set: func(p *profiles.SettingsPatch, v string) error {
			b, err := parseBoolText(v)
			if err == nil {
				ensureSniffer(p).ParsePureIP = b
			}
			return err
		},
		clear: func(p *profiles.SettingsPatch) {
			if p.Sniffer != nil {
				p.Sniffer.ParsePureIP = nil
			}
		},
	},
}

func countSettingsFields(p *profiles.SettingsPatch) int {
	if p == nil || p.IsEmpty() {
		return 0
	}
	count := 0
	for _, field := range settingFields {
		if _, set := field.get(p); set {
			count++
		}
	}
	return count
}

func (m *profilesModel) currentSettingsPatch() *profiles.SettingsPatch {
	if m.settingsGlobal {
		if m.globalSettings == nil {
			return &profiles.SettingsPatch{}
		}
		return m.globalSettings.Clone()
	}
	if entry, ok := m.entryAt(m.cursor); ok && entry.Settings != nil {
		return entry.Settings.Clone()
	}
	return &profiles.SettingsPatch{}
}

func (m *profilesModel) saveCurrentSettings(patch *profiles.SettingsPatch) (string, bool) {
	if m.settingsGlobal {
		if err := m.store.SetGlobalSettings(m.ctx, patch); err != nil {
			return "save global settings failed: " + err.Error(), true
		}
		m.syncFromStore()
		return "saved global settings (apply profile to take effect)", false
	}
	entry, ok := m.entryAt(m.cursor)
	if !ok {
		return "no profile selected", true
	}
	if err := m.store.SetProfileSettings(m.ctx, entry.ID, patch); err != nil {
		return "save profile settings failed: " + err.Error(), true
	}
	m.syncFromStore()
	return fmt.Sprintf("saved settings for %s (press A to apply)", termtext.SingleLine(entry.Name)), false
}

func (m *profilesModel) handleSettingsKey(key tea.KeyPressMsg) (tea.Cmd, string, bool) {
	if m.editingSetting {
		return m.handleSettingEditKey(key)
	}
	switch key.Code {
	case tea.KeyTab:
		m.subView = profileSubList
		return nil, "", false
	case tea.KeyEsc:
		m.subView = profileSubList
		return nil, "", false
	case tea.KeyUp:
		m.settingsCursor = normalizedCursor(m.settingsCursor-1, len(settingFields))
	case tea.KeyDown:
		m.settingsCursor = normalizedCursor(m.settingsCursor+1, len(settingFields))
	case tea.KeyPgUp:
		m.settingsCursor = normalizedCursor(m.settingsCursor-8, len(settingFields))
	case tea.KeyPgDown:
		m.settingsCursor = normalizedCursor(m.settingsCursor+8, len(settingFields))
	case tea.KeyHome:
		m.settingsCursor = 0
	case tea.KeyEnd:
		m.settingsCursor = len(settingFields) - 1
	case tea.KeyBackspace:
		return m.clearSelectedSetting()
	case tea.KeyEnter, tea.KeySpace:
		return m.activateSelectedSetting()
	default:
		switch key.Text {
		case "k":
			m.settingsCursor = normalizedCursor(m.settingsCursor-1, len(settingFields))
		case "j":
			m.settingsCursor = normalizedCursor(m.settingsCursor+1, len(settingFields))
		case "g":
			if !m.settingsGlobal {
				m.settingsGlobal = true
				return nil, "editing global settings", false
			}
			if _, ok := m.entryAt(m.cursor); ok {
				m.settingsGlobal = false
				return nil, "editing profile settings", false
			}
			return nil, "no profile selected for per-profile settings", true
		case "x":
			return m.clearSelectedSetting()
		case "C":
			status, isErr := m.saveCurrentSettings(nil)
			return nil, status, isErr
		case "v":
			return m.openPreview()
		case "A":
			return m.applyProfile(m.cursor)
		}
	}
	return nil, "", false
}

func (m *profilesModel) activateSelectedSetting() (tea.Cmd, string, bool) {
	if m.settingsCursor < 0 || m.settingsCursor >= len(settingFields) {
		return nil, "", false
	}
	field := settingFields[m.settingsCursor]
	patch := m.currentSettingsPatch()
	if patch == nil {
		patch = &profiles.SettingsPatch{}
	}
	cur, set := field.get(patch)

	switch field.kind {
	case settingBool:
		if !set {
			_ = field.set(patch, "on")
		} else if cur == "on" {
			_ = field.set(patch, "off")
		} else {
			field.clear(patch)
		}
		status, isErr := m.saveCurrentSettings(patch)
		return nil, status, isErr
	case settingEnum:
		if !set {
			_ = field.set(patch, field.options[0])
		} else {
			nextIdx := -1
			for i, opt := range field.options {
				if opt == cur {
					nextIdx = i + 1
					break
				}
			}
			if nextIdx < 0 || nextIdx >= len(field.options) {
				field.clear(patch)
			} else {
				_ = field.set(patch, field.options[nextIdx])
			}
		}
		status, isErr := m.saveCurrentSettings(patch)
		return nil, status, isErr
	default:
		m.editingSetting = true
		m.input = cur
		return nil, fmt.Sprintf("edit %s (empty to clear)", field.label), false
	}
}

func (m *profilesModel) clearSelectedSetting() (tea.Cmd, string, bool) {
	if m.settingsCursor < 0 || m.settingsCursor >= len(settingFields) {
		return nil, "", false
	}
	patch := m.currentSettingsPatch()
	if patch == nil {
		return nil, "", false
	}
	settingFields[m.settingsCursor].clear(patch)
	status, isErr := m.saveCurrentSettings(patch)
	return nil, status, isErr
}

func (m *profilesModel) handleSettingEditKey(key tea.KeyPressMsg) (tea.Cmd, string, bool) {
	switch key.Code {
	case tea.KeyEsc:
		m.editingSetting = false
		m.input = ""
		return nil, "", false
	case tea.KeyEnter:
		field := settingFields[m.settingsCursor]
		patch := m.currentSettingsPatch()
		if patch == nil {
			patch = &profiles.SettingsPatch{}
		}
		val := strings.TrimSpace(m.input)
		if val == "" {
			field.clear(patch)
		} else if err := field.set(patch, val); err != nil {
			return nil, err.Error(), true
		}
		m.editingSetting = false
		m.input = ""
		status, isErr := m.saveCurrentSettings(patch)
		return nil, status, isErr
	case tea.KeyBackspace:
		m.input = removeLastRune(m.input)
	default:
		m.input = appendKeyRunes(m.input, key)
	}
	return nil, "", false
}

func (m *profilesModel) renderSettingsView() string {
	var b strings.Builder
	scopeText := "Global (all profiles)"
	if !m.settingsGlobal {
		if entry, ok := m.entryAt(m.cursor); ok {
			scopeText = "Profile: " + termtext.SingleLine(entry.Name)
		} else {
			m.settingsGlobal = true
		}
	}
	b.WriteString(m.renderSubHeader() + "\n")
	b.WriteString(renderTextLine(m.width,
		segment(stMuted, "Scope: "),
		segment(stCyan, scopeText),
		segment(stMuted, "   (g switch scope, unset fields inherit from YAML)"),
	) + "\n\n")

	if m.editingSetting {
		field := settingFields[m.settingsCursor]
		b.WriteString(renderTextLine(m.width,
			segment(stTitle, field.label),
			segment(stMuted, "  "+field.hint),
		) + "\n\n")
		b.WriteString(renderTextLine(m.width,
			segment(stMuted, "Value: "),
			segment(stBase, termtext.Truncate(m.input, m.width)),
			segment(stMark, "\u2588"),
		) + "\n\n")
		b.WriteString(renderTextLine(m.width, segment(stMuted, "enter save (empty clears to inherit)  esc cancel")))
		return b.String()
	}

	patch := m.currentSettingsPatch()
	if patch == nil {
		patch = &profiles.SettingsPatch{}
	}
	globalPatch := m.globalSettings

	view := m.height - 3
	if view < 1 {
		view = 1
	}
	m.settingsScroll = clampScroll(m.settingsCursor, m.settingsScroll, view, len(settingFields))
	end := m.settingsScroll + view
	if end > len(settingFields) {
		end = len(settingFields)
	}

	for i := m.settingsScroll; i < end; i++ {
		field := settingFields[i]
		selected := i == m.settingsCursor
		cur, curStyle, labelStyle := "  ", stPlain, stPlain
		secStyle := stMuted
		if selected {
			cur, curStyle = "\u25b8 ", stSelMark
			labelStyle = stSelName
			secStyle = stBase
		}
		val, set := field.get(patch)
		valStyle := stOK
		if !set {
			valStyle = secStyle
			if !m.settingsGlobal && globalPatch != nil {
				if gVal, gSet := field.get(globalPatch); gSet {
					val = "(global: " + termtext.SingleLine(gVal) + ")"
				} else {
					val = "(inherit)"
				}
			} else {
				val = "(inherit)"
			}
		} else {
			val = termtext.SingleLine(val)
		}
		parts := []textSegment{
			segment(curStyle, cur),
			segment(secStyle, termtext.PadRight("["+field.section+"]", 10)),
			segment(labelStyle, termtext.PadRight(field.label, 26)),
			segment(valStyle, val),
		}
		if i > m.settingsScroll {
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
