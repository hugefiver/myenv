package profiles

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dop251/goja"
	"gopkg.in/yaml.v3"
)

const scriptExecutionTimeout = 5 * time.Second

// ComposeResult describes a composed Mihomo configuration and which overrides ran.
type ComposeResult struct {
	Payload []byte
	Applied []string
	Logs    []string
}

// Compose computes the final YAML payload for profile id without modifying stored source bytes.
func (s *Store) Compose(id string) ([]byte, error) {
	return s.compose(id)
}

// ComposeWithReport computes the final YAML payload and lists applied overrides and script logs.
func (s *Store) ComposeWithReport(id string) (ComposeResult, error) {
	return s.composeWithReport(id)
}

func (s *Store) compose(id string) ([]byte, error) {
	res, err := s.composeWithReport(id)
	if err != nil {
		return nil, err
	}
	return res.Payload, nil
}

func (s *Store) composeWithReport(id string) (ComposeResult, error) {
	snap := s.Snapshot()
	pos := profilePosition(snap, id)
	if pos < 0 {
		return ComposeResult{}, ErrProfileNotFound
	}
	entry := snap.Profiles[pos]
	raw, err := s.Read(id)
	if err != nil {
		return ComposeResult{}, err
	}

	merges, scripts := resolveOverridePipeline(snap, entry)
	hasGlobalSettings := !snap.GlobalSettings.IsEmpty()
	hasProfileSettings := !entry.Settings.IsEmpty()
	if len(merges) == 0 && len(scripts) == 0 && !hasGlobalSettings && !hasProfileSettings {
		return ComposeResult{Payload: raw}, nil
	}

	cfg, err := decodeYAMLMap(raw)
	if err != nil {
		return ComposeResult{}, fmt.Errorf("parse profile YAML: %w", err)
	}

	var applied []string
	var logs []string

	for _, ov := range merges {
		ovData, err := s.ReadOverride(ov.ID)
		if err != nil {
			return ComposeResult{}, fmt.Errorf("read merge %q: %w", ov.Name, err)
		}
		patch, err := decodeYAMLMap(ovData)
		if err != nil {
			return ComposeResult{}, fmt.Errorf("parse merge %q: %w", ov.Name, err)
		}
		mergeMaps(cfg, patch)
		applied = append(applied, "merge:"+ov.Name)
	}

	for _, ov := range scripts {
		ovData, err := s.ReadOverride(ov.ID)
		if err != nil {
			return ComposeResult{}, fmt.Errorf("read script %q: %w", ov.Name, err)
		}
		nextCfg, scriptLogs, err := runOverrideScript(string(ovData), cfg, entry.Name)
		if err != nil {
			return ComposeResult{}, fmt.Errorf("script %q: %w", ov.Name, err)
		}
		cfg = nextCfg
		logs = append(logs, scriptLogs...)
		applied = append(applied, "script:"+ov.Name)
	}

	if hasGlobalSettings {
		snap.GlobalSettings.ApplyTo(cfg)
		applied = append(applied, "settings:global")
	}
	if hasProfileSettings {
		entry.Settings.ApplyTo(cfg)
		applied = append(applied, "settings:"+entry.Name)
	}

	encoded, err := encodeYAMLMap(cfg)
	if err != nil {
		return ComposeResult{}, fmt.Errorf("encode composed YAML: %w", err)
	}
	if int64(len(encoded)) > MaxProfileBytes {
		return ComposeResult{}, exceedsLimitError()
	}
	return ComposeResult{
		Payload: encoded,
		Applied: applied,
		Logs:    logs,
	}, nil
}

// resolveOverridePipeline returns enabled overrides ordered as:
// global merges -> profile merges -> global scripts -> profile scripts (deduplicated).
func resolveOverridePipeline(snap Snapshot, entry Entry) (merges []OverrideEntry, scripts []OverrideEntry) {
	byID := make(map[string]OverrideEntry, len(snap.Overrides))
	seen := make(map[string]struct{}, len(snap.Overrides))
	for _, ov := range snap.Overrides {
		byID[ov.ID] = ov
		if !ov.Enabled || !ov.Global {
			continue
		}
		seen[ov.ID] = struct{}{}
		if ov.Kind == OverrideScript {
			scripts = append(scripts, ov)
		} else {
			merges = append(merges, ov)
		}
	}
	for _, refID := range entry.Overrides {
		if _, already := seen[refID]; already {
			continue
		}
		ov, ok := byID[refID]
		if !ok || !ov.Enabled {
			continue
		}
		seen[refID] = struct{}{}
		if ov.Kind == OverrideScript {
			scripts = append(scripts, ov)
		} else {
			merges = append(merges, ov)
		}
	}
	return merges, scripts
}

func decodeYAMLMap(data []byte) (map[string]any, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return map[string]any{}, nil
	}
	var root any
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	if root == nil {
		return map[string]any{}, nil
	}
	normalized := normalizeValue(root)
	m, ok := normalized.(map[string]any)
	if !ok {
		return nil, errors.New("root YAML document must be a mapping")
	}
	return m, nil
}

func encodeYAMLMap(cfg map[string]any) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(cfg); err != nil {
		_ = enc.Close()
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// mergeMaps deep-merges patch into dst.
// Supports Clash Verge / Mihomo Party prepend-<key> and append-<key> list directives.
func mergeMaps(dst, patch map[string]any) {
	// Pass 1: apply regular keys so prepend/append can combine with newly provided or existing slices.
	for k, v := range patch {
		if strings.HasPrefix(k, "prepend-") || strings.HasPrefix(k, "append-") {
			continue
		}
		patchMap, patchIsMap := v.(map[string]any)
		if patchIsMap {
			if dstMap, dstIsMap := dst[k].(map[string]any); dstIsMap && dstMap != nil {
				mergeMaps(dstMap, patchMap)
				continue
			}
			copied := map[string]any{}
			mergeMaps(copied, patchMap)
			dst[k] = copied
			continue
		}
		dst[k] = deepCopyValue(v)
	}

	// Pass 2: apply prepend-* and append-* list directives.
	for k, v := range patch {
		switch {
		case strings.HasPrefix(k, "prepend-"):
			target := strings.TrimPrefix(k, "prepend-")
			if target == "" {
				continue
			}
			items, ok := v.([]any)
			if !ok {
				continue
			}
			existing, _ := dst[target].([]any)
			combined := make([]any, 0, len(items)+len(existing))
			for _, item := range items {
				combined = append(combined, deepCopyValue(item))
			}
			combined = append(combined, existing...)
			dst[target] = combined
		case strings.HasPrefix(k, "append-"):
			target := strings.TrimPrefix(k, "append-")
			if target == "" {
				continue
			}
			items, ok := v.([]any)
			if !ok {
				continue
			}
			existing, _ := dst[target].([]any)
			combined := make([]any, 0, len(existing)+len(items))
			combined = append(combined, existing...)
			for _, item := range items {
				combined = append(combined, deepCopyValue(item))
			}
			dst[target] = combined
		}
	}
}

func runOverrideScript(source string, cfg map[string]any, profileName string) (map[string]any, []string, error) {
	vm := goja.New()
	var logs []string
	const maxLogLines = 32
	consoleObj := vm.NewObject()
	logFn := func(call goja.FunctionCall) goja.Value {
		if len(logs) < maxLogLines {
			parts := make([]string, len(call.Arguments))
			for i, arg := range call.Arguments {
				parts[i] = arg.String()
			}
			logs = append(logs, strings.Join(parts, " "))
		}
		return goja.Undefined()
	}
	_ = consoleObj.Set("log", logFn)
	_ = consoleObj.Set("info", logFn)
	_ = consoleObj.Set("warn", logFn)
	_ = consoleObj.Set("error", logFn)
	_ = vm.Set("console", consoleObj)

	timer := time.AfterFunc(scriptExecutionTimeout, func() {
		vm.Interrupt("script execution timed out")
	})
	defer timer.Stop()

	if _, err := vm.RunString(source); err != nil {
		return nil, logs, err
	}
	mainVal := vm.Get("main")
	mainFn, ok := goja.AssertFunction(mainVal)
	if !ok {
		return nil, logs, errors.New("script must define function main(config, profileName)")
	}

	jsConfig := toGojaValue(vm, cfg)
	resultVal, err := mainFn(goja.Undefined(), jsConfig, vm.ToValue(profileName))
	if err != nil {
		return nil, logs, err
	}
	if resultVal == nil || goja.IsUndefined(resultVal) || goja.IsNull(resultVal) {
		return nil, logs, errors.New("main() must return a config object")
	}
	exported := normalizeValue(resultVal.Export())
	outMap, ok := exported.(map[string]any)
	if !ok {
		return nil, logs, fmt.Errorf("main() must return a mapping object, got %T", exported)
	}
	return outMap, logs, nil
}

func toGojaValue(vm *goja.Runtime, v any) goja.Value {
	switch val := v.(type) {
	case map[string]any:
		obj := vm.NewObject()
		for k, item := range val {
			_ = obj.Set(k, toGojaValue(vm, item))
		}
		return obj
	case []any:
		elems := make([]any, len(val))
		for i, item := range val {
			elems[i] = toGojaValue(vm, item)
		}
		return vm.NewArray(elems...)
	default:
		return vm.ToValue(val)
	}
}

func normalizeValue(v any) any {
	switch val := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[k] = normalizeValue(item)
		}
		return out
	case map[any]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[fmt.Sprint(k)] = normalizeValue(item)
		}
		return out
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = normalizeValue(item)
		}
		return out
	default:
		return val
	}
}

func deepCopyValue(v any) any {
	switch val := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[k] = deepCopyValue(item)
		}
		return out
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = deepCopyValue(item)
		}
		return out
	default:
		return val
	}
}
