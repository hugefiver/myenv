package profiles

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
)

var profileIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

func (s *Store) loadIndex() (Snapshot, bool, error) {
	index := s.indexPath()
	info, err := os.Lstat(index)
	if errors.Is(err, os.ErrNotExist) {
		return Snapshot{}, false, nil
	}
	if err != nil {
		return Snapshot{}, false, fmt.Errorf("stat profiles metadata: %w", err)
	}
	if !info.Mode().IsRegular() {
		return Snapshot{}, false, errors.New("profiles metadata is not a regular file")
	}

	file, err := os.Open(index)
	if err != nil {
		return Snapshot{}, false, fmt.Errorf("open profiles metadata: %w", err)
	}
	data, readErr := readBounded(file)
	closeErr := file.Close()
	if readErr != nil {
		return Snapshot{}, false, fmt.Errorf("read profiles metadata: %w", readErr)
	}
	if closeErr != nil {
		return Snapshot{}, false, fmt.Errorf("close profiles metadata: %w", closeErr)
	}

	state, err := decodeSnapshot(data)
	if err != nil {
		return Snapshot{}, false, fmt.Errorf("decode profiles metadata: %w", err)
	}
	return state, true, nil
}

func (s *Store) writeIndex(state Snapshot) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("encode profiles metadata: %w", err)
	}
	data = append(data, '\n')
	return atomicWrite(s.indexPath(), data, s.replaceFn)
}

func emptySnapshot() Snapshot {
	return Snapshot{Version: 1, Profiles: []Entry{}}
}

func cloneSnapshot(state Snapshot) Snapshot {
	out := state
	out.Profiles = make([]Entry, len(state.Profiles))
	for i, entry := range state.Profiles {
		if entry.Subscription != nil {
			sub := *entry.Subscription
			entry.Subscription = &sub
		}
		if len(entry.Overrides) > 0 {
			entry.Overrides = append([]string(nil), entry.Overrides...)
		} else {
			entry.Overrides = nil
		}
		entry.Settings = entry.Settings.Clone()
		out.Profiles[i] = entry
	}
	if len(state.Overrides) > 0 {
		out.Overrides = append([]OverrideEntry(nil), state.Overrides...)
	} else {
		out.Overrides = nil
	}
	out.GlobalSettings = state.GlobalSettings.Clone()
	return out
}

func parseSubscriptionHeader(raw string) *SubscriptionInfo {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var info SubscriptionInfo
	found := false
	for _, part := range strings.Split(raw, ";") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(kv[0]))
		val, err := strconv.ParseInt(strings.TrimSpace(kv[1]), 10, 64)
		if err != nil || val < 0 {
			continue
		}
		switch key {
		case "upload":
			info.Upload = val
			found = true
		case "download":
			info.Download = val
			found = true
		case "total":
			info.Total = val
			found = true
		case "expire":
			info.Expire = val
			found = true
		}
	}
	if !found {
		return nil
	}
	return &info
}

func validateSnapshot(state Snapshot) error {
	if state.Version != 1 {
		return fmt.Errorf("unsupported profiles metadata version %d", state.Version)
	}
	known := make(map[string]struct{}, len(state.Profiles))
	for _, entry := range state.Profiles {
		if !profileIDPattern.MatchString(entry.ID) {
			return fmt.Errorf("invalid profile ID %q", entry.ID)
		}
		if _, exists := known[entry.ID]; exists {
			return fmt.Errorf("duplicate profile ID %q", entry.ID)
		}
		known[entry.ID] = struct{}{}
		if entry.Name == "" {
			return fmt.Errorf("profile %q has an empty name", entry.ID)
		}
		if entry.Kind != KindFile && entry.Kind != KindURL {
			return fmt.Errorf("profile %q has invalid kind %q", entry.ID, entry.Kind)
		}
		if entry.File != profileFileName(entry.ID) {
			return fmt.Errorf("profile %q has invalid owned path %q", entry.ID, entry.File)
		}
		if entry.CreatedAt.IsZero() || entry.UpdatedAt.IsZero() {
			return fmt.Errorf("profile %q has zero timestamps", entry.ID)
		}
		if entry.UpdatedAt.Before(entry.CreatedAt) {
			return fmt.Errorf("profile %q updated before creation", entry.ID)
		}
		switch entry.Kind {
		case KindFile:
			if entry.URL != "" {
				return fmt.Errorf("file profile %q has a URL", entry.ID)
			}
		case KindURL:
			if err := validateProfileURL(entry.URL); err != nil {
				return fmt.Errorf("URL profile %q: %w", entry.ID, err)
			}
		}
	}
	if state.ActiveID != "" {
		if _, exists := known[state.ActiveID]; !exists {
			return fmt.Errorf("active profile %q does not exist", state.ActiveID)
		}
	}
	knownOverrides := make(map[string]struct{}, len(state.Overrides))
	for _, ov := range state.Overrides {
		if !profileIDPattern.MatchString(ov.ID) {
			return fmt.Errorf("invalid override ID %q", ov.ID)
		}
		if _, exists := knownOverrides[ov.ID]; exists {
			return fmt.Errorf("duplicate override ID %q", ov.ID)
		}
		knownOverrides[ov.ID] = struct{}{}
		if ov.Name == "" {
			return fmt.Errorf("override %q has an empty name", ov.ID)
		}
		if ov.Kind != OverrideMerge && ov.Kind != OverrideScript {
			return fmt.Errorf("override %q has invalid kind %q", ov.ID, ov.Kind)
		}
		if ov.File != overrideFileName(ov.ID, ov.Kind) {
			return fmt.Errorf("override %q has invalid owned path %q", ov.ID, ov.File)
		}
		if ov.CreatedAt.IsZero() || ov.UpdatedAt.IsZero() {
			return fmt.Errorf("override %q has zero timestamps", ov.ID)
		}
		if ov.UpdatedAt.Before(ov.CreatedAt) {
			return fmt.Errorf("override %q updated before creation", ov.ID)
		}
	}
	for _, entry := range state.Profiles {
		for _, ovID := range entry.Overrides {
			if _, exists := knownOverrides[ovID]; !exists {
				return fmt.Errorf("profile %q references unknown override %q", entry.ID, ovID)
			}
		}
	}
	return nil
}

func decodeSnapshot(data []byte) (Snapshot, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	var state Snapshot
	if err := decoder.Decode(&state); err != nil {
		return Snapshot{}, err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return Snapshot{}, errors.New("trailing JSON in profiles metadata")
		}
		return Snapshot{}, fmt.Errorf("trailing data in profiles metadata: %w", err)
	}
	return state, nil
}

func validateProfileURL(rawURL string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("invalid profile URL: %w", err)
	}
	if !parsed.IsAbs() || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.Hostname() == "" || parsed.User != nil {
		return fmt.Errorf("invalid profile URL %q", rawURL)
	}
	return nil
}

func profileNameFromURL(rawURL string) (string, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("invalid final profile URL: %w", err)
	}
	name := path.Base(strings.Trim(parsed.Path, "/"))
	if name == "." || name == "" {
		name = parsed.Hostname()
	}
	if name == "" {
		return "", fmt.Errorf("invalid final profile URL %q", rawURL)
	}
	return name, nil
}

func profileFileName(id string) string {
	return profileDirectoryName + "/" + id + ".yaml"
}

func overrideExt(kind OverrideKind) string {
	if kind == OverrideScript {
		return ".js"
	}
	return ".yaml"
}

func overrideFileName(id string, kind OverrideKind) string {
	return overrideDirectoryName + "/" + id + overrideExt(kind)
}
