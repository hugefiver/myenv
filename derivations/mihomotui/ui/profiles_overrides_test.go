package ui

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"mihomotui/internal/termtext"
)

func TestProfilesOverridesSettingsAndPreviewFlow(t *testing.T) {
	var appliedPayload string
	model, store, _, closeServer := newProfileTestModel(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/configs" && r.Method == http.MethodPut {
			var body struct {
				Payload string `json:"payload"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			appliedPayload = body.Payload
			w.WriteHeader(http.StatusNoContent)
			return
		}
		http.NotFound(w, r)
	}))
	defer closeServer()
	model.width, model.height = 100, 26

	entry := importProfileFile(t, store, "mode: rule\ntun:\n  enable: false\n  stack: gvisor\n")
	model.syncFromStore()

	// Switch to Overrides sub-view via 'o' and create a merge override.
	model.handleKey(tea.KeyPressMsg{Code: 'o', Text: "o"})
	if model.subView != profileSubOverrides {
		t.Fatalf("subView = %d, want overrides", model.subView)
	}
	model.handleKey(tea.KeyPressMsg{Code: 'n', Text: "n"})
	model.input = "my-merge"
	_, status, isErr := model.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if isErr || !strings.Contains(status, "created merge: my-merge") {
		t.Fatalf("create merge status = %q, err=%v", status, isErr)
	}
	ovPath, err := store.OverridePath(model.overrides[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ovPath, []byte("allow-lan: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Switch to Global Settings via 'tab', toggle tun.enable -> on.
	model.handleKey(tea.KeyPressMsg{Code: tea.KeyTab})
	if model.subView != profileSubSettings || !model.settingsGlobal {
		t.Fatalf("subView=%d settingsGlobal=%v, want settings global", model.subView, model.settingsGlobal)
	}
	for i, f := range settingFields {
		if f.label == "tun.enable" {
			model.settingsCursor = i
			break
		}
	}
	_, status, isErr = model.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if isErr || !strings.Contains(status, "saved global settings") {
		t.Fatalf("toggle global tun.enable = %q, err=%v", status, isErr)
	}

	// Switch scope to profile settings via 'g', set dns.nameserver via text edit.
	model.handleKey(tea.KeyPressMsg{Code: 'g', Text: "g"})
	if model.settingsGlobal {
		t.Fatal("g did not switch to profile settings scope")
	}
	for i, f := range settingFields {
		if f.label == "dns.nameserver" {
			model.settingsCursor = i
			break
		}
	}
	model.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !model.editingSetting {
		t.Fatal("enter on list setting did not open inline editor")
	}
	model.input = "https://doh.pub/dns-query, 223.5.5.5"
	_, status, isErr = model.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if isErr || !strings.Contains(status, "saved settings for") {
		t.Fatalf("save profile dns.nameserver = %q, err=%v", status, isErr)
	}

	// Open preview via 'v', verify pipeline & composed YAML, then press Enter to apply!
	model.handleKey(tea.KeyPressMsg{Code: 'v', Text: "v"})
	if !model.previewOpen || model.previewErr != "" {
		t.Fatalf("previewOpen=%v err=%q", model.previewOpen, model.previewErr)
	}
	previewText := termtext.Multiline(model.View())
	if !strings.Contains(previewText, "merge:my-merge") || !strings.Contains(previewText, "doh.pub") || !strings.Contains(previewText, "allow-lan: true") {
		t.Fatalf("preview view missing composed content:\n%s", previewText)
	}

	cmd, _, isErr := model.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil || isErr {
		t.Fatalf("apply from preview failed: cmd=%v isErr=%v", cmd != nil, isErr)
	}
	status, isErr = executeProfileCommand(t, model, cmd)
	if isErr || !strings.HasPrefix(status, "activated: ") {
		t.Fatalf("activate status = %q, err=%v", status, isErr)
	}
	if !strings.Contains(appliedPayload, "allow-lan: true") || !strings.Contains(appliedPayload, "enable: true") || !strings.Contains(appliedPayload, "https://doh.pub/dns-query") {
		t.Fatalf("applied payload missing overrides/settings:\n%s", appliedPayload)
	}

	// Verify importing a JS script file via Overrides 'i' works.
	jsFile := filepath.Join(t.TempDir(), "custom.js")
	if err := os.WriteFile(jsFile, []byte("function main(c){ c.ipv6 = true; return c; }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	model.subView = profileSubOverrides
	model.handleKey(tea.KeyPressMsg{Code: 'i', Text: "i"})
	model.input = jsFile
	_, status, isErr = model.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if isErr || !strings.Contains(status, "imported override: custom.js") {
		t.Fatalf("import override status = %q, err=%v", status, isErr)
	}
	composed, err := store.Compose(entry.ID)
	if err != nil || !strings.Contains(string(composed), "ipv6: true") {
		t.Fatalf("Compose() after JS import = %q, %v", composed, err)
	}
}
