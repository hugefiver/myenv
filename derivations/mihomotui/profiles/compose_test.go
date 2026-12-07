package profiles

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func boolPtr(v bool) *bool       { return &v }
func intPtr(v int) *int          { return &v }
func strPtr(v string) *string    { return &v }

func TestComposePipelineMergeScriptAndLayeredSettings(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store, err := Open(root, nil)
	if err != nil {
		t.Fatal(err)
	}

	rawYAML := `mixed-port: 7890
mode: rule
dns:
  enable: false
  nameserver:
    - 8.8.8.8
tun:
  enable: false
  stack: gvisor
rules:
  - MATCH,PROXY
`
	srcPath := filepath.Join(t.TempDir(), "sub.yaml")
	if err := os.WriteFile(srcPath, []byte(rawYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	entry, err := store.ImportFile(ctx, srcPath)
	if err != nil {
		t.Fatal(err)
	}

	// Fast path: untouched bytes when no overrides or settings exist.
	plain, err := store.Compose(entry.ID)
	if err != nil {
		t.Fatal(err)
	}
	if string(plain) != rawYAML {
		t.Fatalf("fast-path Compose() altered raw bytes:\ngot:\n%s\nwant:\n%s", plain, rawYAML)
	}

	// 1. Global merge: prepend/append rules + nested prepend-nameserver.
	globalMerge, err := store.CreateOverride(ctx, "global-rules", OverrideMerge, true, []byte(`
prepend-rules:
  - DOMAIN-SUFFIX,local.test,DIRECT
append-rules:
  - DOMAIN-SUFFIX,tail.test,REJECT
dns:
  prepend-nameserver:
    - 223.5.5.5
`))
	if err != nil {
		t.Fatal(err)
	}

	// 2. Local merge bound to this profile.
	localMerge, err := store.CreateOverride(ctx, "profile-extra", OverrideMerge, false, []byte(`
allow-lan: true
`))
	if err != nil {
		t.Fatal(err)
	}
	if attached, err := store.ToggleProfileOverride(ctx, entry.ID, localMerge.ID); err != nil || !attached {
		t.Fatalf("ToggleProfileOverride() = %v, %v", attached, err)
	}

	// 3. Global JS script: inspects profileName, logs, and adds a custom header rule + sets mode.
	_, err = store.CreateOverride(ctx, "js-hook", OverrideScript, true, []byte(`
function main(config, profileName) {
  console.log("processing", profileName);
  config.rules = config.rules || [];
  config.rules.unshift("DOMAIN,script.test,DIRECT");
  config.mode = "global";
  config["script-seen"] = profileName;
  return config;
}
`))
	if err != nil {
		t.Fatal(err)
	}

	// 4. Global settings override: enables DNS + TUN with mixed stack + overrides mode back to rule.
	if err := store.SetGlobalSettings(ctx, &SettingsPatch{
		Mode: strPtr("rule"),
		DNS: &DNSPatch{
			Enable:       boolPtr(true),
			EnhancedMode: strPtr("fake-ip"),
			Nameserver:   []string{"https://doh.pub/dns-query"},
		},
		Tun: &TunPatch{
			Enable:       boolPtr(true),
			Stack:        strPtr("mixed"),
			AutoRoute:    boolPtr(true),
			AutoRedirect: boolPtr(true),
		},
		Sniffer: &SnifferPatch{
			Enable: boolPtr(true),
		},
	}); err != nil {
		t.Fatal(err)
	}

	// 5. Per-profile settings override: switches only tun.stack to system and mixed-port to 7899;
	// leaves global DNS and tun.enable intact!
	if err := store.SetProfileSettings(ctx, entry.ID, &SettingsPatch{
		MixedPort: intPtr(7899),
		Tun: &TunPatch{
			Stack: strPtr("system"),
		},
	}); err != nil {
		t.Fatal(err)
	}

	res, err := store.ComposeWithReport(entry.ID)
	if err != nil {
		t.Fatalf("ComposeWithReport() failed: %v", err)
	}
	if len(res.Logs) != 1 || res.Logs[0] != "processing sub.yaml" {
		t.Fatalf("script logs = %v, want [processing sub.yaml]", res.Logs)
	}
	wantApplied := []string{"merge:global-rules", "merge:profile-extra", "script:js-hook", "settings:global", "settings:sub.yaml"}
	if strings.Join(res.Applied, ",") != strings.Join(wantApplied, ",") {
		t.Fatalf("applied = %v, want %v", res.Applied, wantApplied)
	}

	var out map[string]any
	if err := yaml.Unmarshal(res.Payload, &out); err != nil {
		t.Fatalf("unmarshal composed YAML: %v\n%s", err, res.Payload)
	}
	if _, leaked := out["prepend-rules"]; leaked {
		t.Fatal("prepend-rules directive leaked into output YAML")
	}
	if out["mode"] != "rule" || out["mixed-port"] != 7899 || out["allow-lan"] != true || out["script-seen"] != "sub.yaml" {
		t.Fatalf("unexpected top-level fields: %#v", out)
	}

	rules, _ := out["rules"].([]any)
	wantRules := []string{
		"DOMAIN,script.test,DIRECT",
		"DOMAIN-SUFFIX,local.test,DIRECT",
		"MATCH,PROXY",
		"DOMAIN-SUFFIX,tail.test,REJECT",
	}
	if len(rules) != len(wantRules) {
		t.Fatalf("rules = %v, want %v", rules, wantRules)
	}
	for i, w := range wantRules {
		if rules[i] != w {
			t.Fatalf("rules[%d] = %v, want %q (all=%v)", i, rules[i], w, rules)
		}
	}

	tun := out["tun"].(map[string]any)
	if tun["enable"] != true || tun["stack"] != "system" || tun["auto-route"] != true || tun["auto-redirect"] != true {
		t.Fatalf("unexpected tun section: %#v", tun)
	}
	dns := out["dns"].(map[string]any)
	if dns["enable"] != true || dns["enhanced-mode"] != "fake-ip" {
		t.Fatalf("unexpected dns section: %#v", dns)
	}
	sniffer := out["sniffer"].(map[string]any)
	if sniffer["enable"] != true {
		t.Fatalf("unexpected sniffer section: %#v", sniffer)
	}

	// PrepareActivation stages composed YAML while leaving source profile untouched.
	txn, err := store.PrepareActivation(entry.ID)
	if err != nil {
		t.Fatalf("PrepareActivation() failed: %v", err)
	}
	if err := store.CommitActivation(txn); err != nil {
		t.Fatalf("CommitActivation() failed: %v", err)
	}
	activeBytes, err := os.ReadFile(filepath.Join(root, "active.yaml"))
	if err != nil || !strings.Contains(string(activeBytes), "stack: system") {
		t.Fatalf("active.yaml missing composed overrides: %q, %v", activeBytes, err)
	}
	sourceBytes, err := store.Read(entry.ID)
	if err != nil || string(sourceBytes) != rawYAML {
		t.Fatalf("source profile was mutated by activation: %q, %v", sourceBytes, err)
	}

	// Reopening store preserves overrides, bindings, and settings; deleting override detaches it.
	reopened, err := Open(root, nil)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	snap := reopened.Snapshot()
	if len(snap.Overrides) != 3 || snap.GlobalSettings == nil || snap.Profiles[0].Settings == nil {
		t.Fatalf("reopened snapshot lost overrides/settings: %+v", snap)
	}
	if _, err := reopened.MoveOverride(ctx, localMerge.ID, -1); err != nil {
		t.Fatal(err)
	}
	if reopened.Snapshot().Overrides[0].ID != localMerge.ID {
		t.Fatalf("MoveOverride did not reorder: %+v", reopened.Snapshot().Overrides)
	}
	if err := reopened.DeleteOverride(ctx, globalMerge.ID); err != nil {
		t.Fatal(err)
	}
	if err := reopened.DeleteOverride(ctx, localMerge.ID); err != nil {
		t.Fatal(err)
	}
	if len(reopened.Snapshot().Profiles[0].Overrides) != 0 {
		t.Fatalf("deleting local override left dangling reference: %+v", reopened.Snapshot().Profiles[0].Overrides)
	}
}

func TestComposeScriptErrorsBlockActivation(t *testing.T) {
	ctx := context.Background()
	store, err := Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	srcPath := filepath.Join(t.TempDir(), "base.yaml")
	if err := os.WriteFile(srcPath, []byte("mode: rule\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	entry, err := store.ImportFile(ctx, srcPath)
	if err != nil {
		t.Fatal(err)
	}

	_, err = store.CreateOverride(ctx, "broken", OverrideScript, true, []byte(`function main(cfg) { return null; }`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.PrepareActivation(entry.ID); err == nil || !strings.Contains(err.Error(), "main() must return a config object") {
		t.Fatalf("PrepareActivation() error = %v, want return validation error", err)
	}
}
