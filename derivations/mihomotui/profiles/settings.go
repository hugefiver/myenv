package profiles

import (
	"context"
	"fmt"
)

// TunPatch holds optional overrides applied to the Mihomo "tun" section before activation.
type TunPatch struct {
	Enable              *bool    `json:"enable,omitempty"`
	Stack               *string  `json:"stack,omitempty"`
	Device              *string  `json:"device,omitempty"`
	AutoRoute           *bool    `json:"auto_route,omitempty"`
	AutoRedirect        *bool    `json:"auto_redirect,omitempty"`
	AutoDetectInterface *bool    `json:"auto_detect_interface,omitempty"`
	StrictRoute         *bool    `json:"strict_route,omitempty"`
	DNSHijack           []string `json:"dns_hijack,omitempty"`
}

// DNSPatch holds optional overrides applied to the Mihomo "dns" section before activation.
type DNSPatch struct {
	Enable            *bool    `json:"enable,omitempty"`
	IPv6              *bool    `json:"ipv6,omitempty"`
	EnhancedMode      *string  `json:"enhanced_mode,omitempty"`
	Listen            *string  `json:"listen,omitempty"`
	FakeIPRange       *string  `json:"fake_ip_range,omitempty"`
	DefaultNameserver []string `json:"default_nameserver,omitempty"`
	Nameserver        []string `json:"nameserver,omitempty"`
	Fallback          []string `json:"fallback,omitempty"`
}

// SnifferPatch holds optional overrides applied to the Mihomo "sniffer" section before activation.
type SnifferPatch struct {
	Enable          *bool `json:"enable,omitempty"`
	ForceDNSMapping *bool `json:"force_dns_mapping,omitempty"`
	ParsePureIP     *bool `json:"parse_pure_ip,omitempty"`
}

// SettingsPatch holds optional top-level and section overrides applied before activation.
// Nil pointers and empty slices are left untouched in the target YAML.
type SettingsPatch struct {
	Mode               *string       `json:"mode,omitempty"`
	LogLevel           *string       `json:"log_level,omitempty"`
	MixedPort          *int          `json:"mixed_port,omitempty"`
	AllowLan           *bool         `json:"allow_lan,omitempty"`
	IPv6               *bool         `json:"ipv6,omitempty"`
	UnifiedDelay       *bool         `json:"unified_delay,omitempty"`
	TCPConcurrent      *bool         `json:"tcp_concurrent,omitempty"`
	FindProcessMode    *string       `json:"find_process_mode,omitempty"`
	ExternalController *string       `json:"external_controller,omitempty"`
	Tun                *TunPatch     `json:"tun,omitempty"`
	DNS                *DNSPatch     `json:"dns,omitempty"`
	Sniffer            *SnifferPatch `json:"sniffer,omitempty"`
}

func cloneBoolPtr(v *bool) *bool {
	if v == nil {
		return nil
	}
	c := *v
	return &c
}

func cloneIntPtr(v *int) *int {
	if v == nil {
		return nil
	}
	c := *v
	return &c
}

func cloneStringPtr(v *string) *string {
	if v == nil {
		return nil
	}
	c := *v
	return &c
}

func cloneStringSlice(v []string) []string {
	if len(v) == 0 {
		return nil
	}
	out := make([]string, len(v))
	copy(out, v)
	return out
}

// IsEmpty reports whether no override fields are set.
func (p *SettingsPatch) IsEmpty() bool {
	if p == nil {
		return true
	}
	if p.Mode != nil || p.LogLevel != nil || p.MixedPort != nil || p.AllowLan != nil ||
		p.IPv6 != nil || p.UnifiedDelay != nil || p.TCPConcurrent != nil ||
		p.FindProcessMode != nil || p.ExternalController != nil {
		return false
	}
	if !p.Tun.IsEmpty() || !p.DNS.IsEmpty() || !p.Sniffer.IsEmpty() {
		return false
	}
	return true
}

// IsEmpty reports whether no TUN fields are set.
func (t *TunPatch) IsEmpty() bool {
	if t == nil {
		return true
	}
	return t.Enable == nil && t.Stack == nil && t.Device == nil &&
		t.AutoRoute == nil && t.AutoRedirect == nil &&
		t.AutoDetectInterface == nil && t.StrictRoute == nil &&
		len(t.DNSHijack) == 0
}

// IsEmpty reports whether no DNS fields are set.
func (d *DNSPatch) IsEmpty() bool {
	if d == nil {
		return true
	}
	return d.Enable == nil && d.IPv6 == nil && d.EnhancedMode == nil &&
		d.Listen == nil && d.FakeIPRange == nil &&
		len(d.DefaultNameserver) == 0 && len(d.Nameserver) == 0 && len(d.Fallback) == 0
}

// IsEmpty reports whether no Sniffer fields are set.
func (s *SnifferPatch) IsEmpty() bool {
	if s == nil {
		return true
	}
	return s.Enable == nil && s.ForceDNSMapping == nil && s.ParsePureIP == nil
}

// Clone returns a deep copy of p, or nil when p is empty.
func (p *SettingsPatch) Clone() *SettingsPatch {
	if p == nil || p.IsEmpty() {
		return nil
	}
	out := &SettingsPatch{
		Mode:               cloneStringPtr(p.Mode),
		LogLevel:           cloneStringPtr(p.LogLevel),
		MixedPort:          cloneIntPtr(p.MixedPort),
		AllowLan:           cloneBoolPtr(p.AllowLan),
		IPv6:               cloneBoolPtr(p.IPv6),
		UnifiedDelay:       cloneBoolPtr(p.UnifiedDelay),
		TCPConcurrent:      cloneBoolPtr(p.TCPConcurrent),
		FindProcessMode:    cloneStringPtr(p.FindProcessMode),
		ExternalController: cloneStringPtr(p.ExternalController),
	}
	if !p.Tun.IsEmpty() {
		out.Tun = &TunPatch{
			Enable:              cloneBoolPtr(p.Tun.Enable),
			Stack:               cloneStringPtr(p.Tun.Stack),
			Device:              cloneStringPtr(p.Tun.Device),
			AutoRoute:           cloneBoolPtr(p.Tun.AutoRoute),
			AutoRedirect:        cloneBoolPtr(p.Tun.AutoRedirect),
			AutoDetectInterface: cloneBoolPtr(p.Tun.AutoDetectInterface),
			StrictRoute:         cloneBoolPtr(p.Tun.StrictRoute),
			DNSHijack:           cloneStringSlice(p.Tun.DNSHijack),
		}
	}
	if !p.DNS.IsEmpty() {
		out.DNS = &DNSPatch{
			Enable:            cloneBoolPtr(p.DNS.Enable),
			IPv6:              cloneBoolPtr(p.DNS.IPv6),
			EnhancedMode:      cloneStringPtr(p.DNS.EnhancedMode),
			Listen:            cloneStringPtr(p.DNS.Listen),
			FakeIPRange:       cloneStringPtr(p.DNS.FakeIPRange),
			DefaultNameserver: cloneStringSlice(p.DNS.DefaultNameserver),
			Nameserver:        cloneStringSlice(p.DNS.Nameserver),
			Fallback:          cloneStringSlice(p.DNS.Fallback),
		}
	}
	if !p.Sniffer.IsEmpty() {
		out.Sniffer = &SnifferPatch{
			Enable:          cloneBoolPtr(p.Sniffer.Enable),
			ForceDNSMapping: cloneBoolPtr(p.Sniffer.ForceDNSMapping),
			ParsePureIP:     cloneBoolPtr(p.Sniffer.ParsePureIP),
		}
	}
	return out
}

// ApplyTo writes all explicitly configured fields onto cfg, preserving unset keys.
func (p *SettingsPatch) ApplyTo(cfg map[string]any) {
	if p == nil || p.IsEmpty() || cfg == nil {
		return
	}
	if p.Mode != nil {
		cfg["mode"] = *p.Mode
	}
	if p.LogLevel != nil {
		cfg["log-level"] = *p.LogLevel
	}
	if p.MixedPort != nil {
		cfg["mixed-port"] = *p.MixedPort
	}
	if p.AllowLan != nil {
		cfg["allow-lan"] = *p.AllowLan
	}
	if p.IPv6 != nil {
		cfg["ipv6"] = *p.IPv6
	}
	if p.UnifiedDelay != nil {
		cfg["unified-delay"] = *p.UnifiedDelay
	}
	if p.TCPConcurrent != nil {
		cfg["tcp-concurrent"] = *p.TCPConcurrent
	}
	if p.FindProcessMode != nil {
		cfg["find-process-mode"] = *p.FindProcessMode
	}
	if p.ExternalController != nil {
		cfg["external-controller"] = *p.ExternalController
	}
	if !p.Tun.IsEmpty() {
		tun := ensureSubMap(cfg, "tun")
		if p.Tun.Enable != nil {
			tun["enable"] = *p.Tun.Enable
		}
		if p.Tun.Stack != nil {
			tun["stack"] = *p.Tun.Stack
		}
		if p.Tun.Device != nil {
			tun["device"] = *p.Tun.Device
		}
		if p.Tun.AutoRoute != nil {
			tun["auto-route"] = *p.Tun.AutoRoute
		}
		if p.Tun.AutoRedirect != nil {
			tun["auto-redirect"] = *p.Tun.AutoRedirect
		}
		if p.Tun.AutoDetectInterface != nil {
			tun["auto-detect-interface"] = *p.Tun.AutoDetectInterface
		}
		if p.Tun.StrictRoute != nil {
			tun["strict-route"] = *p.Tun.StrictRoute
		}
		if len(p.Tun.DNSHijack) > 0 {
			tun["dns-hijack"] = toAnySlice(p.Tun.DNSHijack)
		}
	}
	if !p.DNS.IsEmpty() {
		dns := ensureSubMap(cfg, "dns")
		if p.DNS.Enable != nil {
			dns["enable"] = *p.DNS.Enable
		}
		if p.DNS.IPv6 != nil {
			dns["ipv6"] = *p.DNS.IPv6
		}
		if p.DNS.EnhancedMode != nil {
			dns["enhanced-mode"] = *p.DNS.EnhancedMode
		}
		if p.DNS.Listen != nil {
			dns["listen"] = *p.DNS.Listen
		}
		if p.DNS.FakeIPRange != nil {
			dns["fake-ip-range"] = *p.DNS.FakeIPRange
		}
		if len(p.DNS.DefaultNameserver) > 0 {
			dns["default-nameserver"] = toAnySlice(p.DNS.DefaultNameserver)
		}
		if len(p.DNS.Nameserver) > 0 {
			dns["nameserver"] = toAnySlice(p.DNS.Nameserver)
		}
		if len(p.DNS.Fallback) > 0 {
			dns["fallback"] = toAnySlice(p.DNS.Fallback)
		}
	}
	if !p.Sniffer.IsEmpty() {
		sniffer := ensureSubMap(cfg, "sniffer")
		if p.Sniffer.Enable != nil {
			sniffer["enable"] = *p.Sniffer.Enable
		}
		if p.Sniffer.ForceDNSMapping != nil {
			sniffer["force-dns-mapping"] = *p.Sniffer.ForceDNSMapping
		}
		if p.Sniffer.ParsePureIP != nil {
			sniffer["parse-pure-ip"] = *p.Sniffer.ParsePureIP
		}
	}
}

func ensureSubMap(parent map[string]any, key string) map[string]any {
	if existing, ok := parent[key].(map[string]any); ok && existing != nil {
		return existing
	}
	sub := map[string]any{}
	parent[key] = sub
	return sub
}

func toAnySlice(values []string) []any {
	out := make([]any, len(values))
	for i, v := range values {
		out[i] = v
	}
	return out
}

// SetGlobalSettings persists global pre-apply settings overrides.
func (s *Store) SetGlobalSettings(ctx context.Context, patch *SettingsPatch) error {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	if err := contextError(ctx); err != nil {
		return err
	}
	next := cloneSnapshot(s.Snapshot())
	next.GlobalSettings = patch.Clone()
	if err := s.writeIndexFn(next); err != nil {
		return fmt.Errorf("persist global settings: %w", err)
	}
	s.publish(next)
	return nil
}

// SetProfileSettings persists per-profile pre-apply settings overrides.
func (s *Store) SetProfileSettings(ctx context.Context, profileID string, patch *SettingsPatch) error {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	if err := contextError(ctx); err != nil {
		return err
	}
	current := s.Snapshot()
	position := profilePosition(current, profileID)
	if position < 0 {
		return ErrProfileNotFound
	}
	next := cloneSnapshot(current)
	next.Profiles[position].Settings = patch.Clone()
	if err := s.writeIndexFn(next); err != nil {
		return fmt.Errorf("persist profile settings: %w", err)
	}
	s.publish(next)
	return nil
}
