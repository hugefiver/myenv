package profiles

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	defaultMergeTemplate = `# YAML merge override (maps deep-merge; prepend-*/append-* extend lists)
# prepend-rules:
#   - DOMAIN-SUFFIX,example.com,DIRECT
`
	defaultScriptTemplate = `// Mihomo override script (Clash Verge / Mihomo Party compatible)
function main(config, profileName) {
  return config;
}
`
)

// DefaultOverrideContent returns starter text for a new merge or script override.
func DefaultOverrideContent(kind OverrideKind) string {
	if kind == OverrideScript {
		return defaultScriptTemplate
	}
	return defaultMergeTemplate
}

// CreateOverride creates a new owned merge YAML or JS script override.
func (s *Store) CreateOverride(ctx context.Context, name string, kind OverrideKind, global bool, content []byte) (OverrideEntry, error) {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	if err := contextError(ctx); err != nil {
		return OverrideEntry{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return OverrideEntry{}, errors.New("override name is empty")
	}
	if kind != OverrideMerge && kind != OverrideScript {
		return OverrideEntry{}, fmt.Errorf("invalid override kind %q", kind)
	}
	if len(content) == 0 {
		content = []byte(DefaultOverrideContent(kind))
	}
	if int64(len(content)) > MaxProfileBytes {
		return OverrideEntry{}, exceedsLimitError()
	}
	return s.createOverrideLocked(name, kind, global, content)
}

// ImportOverrideFile copies a local .yaml/.yml or .js file into the override store.
func (s *Store) ImportOverrideFile(ctx context.Context, source string, kind OverrideKind, global bool) (OverrideEntry, error) {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	if err := contextError(ctx); err != nil {
		return OverrideEntry{}, err
	}
	abs, err := filepath.Abs(filepath.Clean(source))
	if err != nil {
		return OverrideEntry{}, fmt.Errorf("resolve override path: %w", err)
	}
	if kind == "" {
		ext := strings.ToLower(filepath.Ext(abs))
		switch ext {
		case ".js", ".mjs", ".cjs":
			kind = OverrideScript
		case ".yaml", ".yml":
			kind = OverrideMerge
		default:
			return OverrideEntry{}, fmt.Errorf("cannot detect override kind from extension %q (use .yaml or .js)", ext)
		}
	}
	if kind != OverrideMerge && kind != OverrideScript {
		return OverrideEntry{}, fmt.Errorf("invalid override kind %q", kind)
	}
	file, err := os.Open(abs)
	if err != nil {
		return OverrideEntry{}, fmt.Errorf("open override source: %w", err)
	}
	info, statErr := file.Stat()
	if statErr != nil {
		_ = file.Close()
		return OverrideEntry{}, fmt.Errorf("stat override source: %w", statErr)
	}
	if !info.Mode().IsRegular() {
		_ = file.Close()
		return OverrideEntry{}, errors.New("override source is not a regular file")
	}
	data, readErr := readBounded(file)
	closeErr := file.Close()
	if readErr != nil {
		return OverrideEntry{}, fmt.Errorf("read override source: %w", readErr)
	}
	if closeErr != nil {
		return OverrideEntry{}, fmt.Errorf("close override source: %w", closeErr)
	}
	if err := contextError(ctx); err != nil {
		return OverrideEntry{}, err
	}
	return s.createOverrideLocked(filepath.Base(abs), kind, global, data)
}

func (s *Store) createOverrideLocked(name string, kind OverrideKind, global bool, data []byte) (OverrideEntry, error) {
	if err := mkdirPrivate(s.overridesDir()); err != nil {
		return OverrideEntry{}, fmt.Errorf("create overrides directory: %w", err)
	}
	current := s.Snapshot()
	id, err := s.newOverrideID(current)
	if err != nil {
		return OverrideEntry{}, err
	}
	target := s.overridePath(id, kind)
	temporary, err := stage(target, data)
	if err != nil {
		return OverrideEntry{}, fmt.Errorf("stage override: %w", err)
	}
	if err := s.replaceFn(temporary, target); err != nil {
		_ = os.Remove(temporary)
		return OverrideEntry{}, fmt.Errorf("commit override: %w", err)
	}

	now := s.now().UTC()
	entry := OverrideEntry{
		ID:        id,
		Name:      name,
		Kind:      kind,
		File:      overrideFileName(id, kind),
		Enabled:   true,
		Global:    global,
		CreatedAt: now,
		UpdatedAt: now,
	}
	next := cloneSnapshot(current)
	next.Overrides = append(next.Overrides, entry)
	if err := s.writeIndexFn(next); err != nil {
		_ = os.Remove(target)
		return OverrideEntry{}, fmt.Errorf("persist override metadata: %w", err)
	}
	s.publish(next)
	return entry, nil
}

func (s *Store) newOverrideID(state Snapshot) (string, error) {
	known := make(map[string]struct{}, len(state.Profiles)+len(state.Overrides))
	for _, entry := range state.Profiles {
		known[entry.ID] = struct{}{}
	}
	for _, ov := range state.Overrides {
		known[ov.ID] = struct{}{}
	}
	for {
		buf := make([]byte, 16)
		if _, err := io.ReadFull(s.random, buf); err != nil {
			return "", fmt.Errorf("generate override ID: %w", err)
		}
		id := hex.EncodeToString(buf)
		if _, exists := known[id]; !exists {
			return id, nil
		}
	}
}

func overridePosition(state Snapshot, id string) int {
	for i := range state.Overrides {
		if state.Overrides[i].ID == id {
			return i
		}
	}
	return -1
}

// OverridePath returns the absolute file path for an owned override.
func (s *Store) OverridePath(id string) (string, error) {
	s.stateMu.RLock()
	var kind OverrideKind
	found := false
	for _, ov := range s.state.Overrides {
		if ov.ID == id {
			kind = ov.Kind
			found = true
			break
		}
	}
	s.stateMu.RUnlock()
	if !found {
		return "", ErrOverrideNotFound
	}
	return s.overridePath(id, kind), nil
}

// ReadOverride returns a bounded copy of an owned override file.
func (s *Store) ReadOverride(id string) ([]byte, error) {
	ovPath, err := s.OverridePath(id)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(ovPath)
	if err != nil {
		return nil, fmt.Errorf("stat override %q: %w", id, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("override %q is not a regular file", id)
	}
	file, err := os.Open(ovPath)
	if err != nil {
		return nil, fmt.Errorf("open override %q: %w", id, err)
	}
	data, readErr := readBounded(file)
	closeErr := file.Close()
	if readErr != nil {
		return nil, fmt.Errorf("read override %q: %w", id, readErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("close override %q: %w", id, closeErr)
	}
	return data, nil
}

// ToggleOverrideEnabled flips whether an override is active.
func (s *Store) ToggleOverrideEnabled(ctx context.Context, id string) (OverrideEntry, error) {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	if err := contextError(ctx); err != nil {
		return OverrideEntry{}, err
	}
	current := s.Snapshot()
	pos := overridePosition(current, id)
	if pos < 0 {
		return OverrideEntry{}, ErrOverrideNotFound
	}
	next := cloneSnapshot(current)
	next.Overrides[pos].Enabled = !next.Overrides[pos].Enabled
	next.Overrides[pos].UpdatedAt = s.now().UTC()
	if err := s.writeIndexFn(next); err != nil {
		return OverrideEntry{}, fmt.Errorf("persist override toggle: %w", err)
	}
	s.publish(next)
	return next.Overrides[pos], nil
}

// ToggleOverrideGlobal flips whether an override applies to all profiles globally.
func (s *Store) ToggleOverrideGlobal(ctx context.Context, id string) (OverrideEntry, error) {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	if err := contextError(ctx); err != nil {
		return OverrideEntry{}, err
	}
	current := s.Snapshot()
	pos := overridePosition(current, id)
	if pos < 0 {
		return OverrideEntry{}, ErrOverrideNotFound
	}
	next := cloneSnapshot(current)
	next.Overrides[pos].Global = !next.Overrides[pos].Global
	next.Overrides[pos].UpdatedAt = s.now().UTC()
	if err := s.writeIndexFn(next); err != nil {
		return OverrideEntry{}, fmt.Errorf("persist override scope: %w", err)
	}
	s.publish(next)
	return next.Overrides[pos], nil
}

// ToggleProfileOverride attaches or detaches overrideID on profileID.
func (s *Store) ToggleProfileOverride(ctx context.Context, profileID, overrideID string) (bool, error) {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	if err := contextError(ctx); err != nil {
		return false, err
	}
	current := s.Snapshot()
	pPos := profilePosition(current, profileID)
	if pPos < 0 {
		return false, ErrProfileNotFound
	}
	if overridePosition(current, overrideID) < 0 {
		return false, ErrOverrideNotFound
	}
	next := cloneSnapshot(current)
	list := next.Profiles[pPos].Overrides
	attached := false
	for i, existing := range list {
		if existing == overrideID {
			list = append(list[:i:i], list[i+1:]...)
			next.Profiles[pPos].Overrides = list
			if err := s.writeIndexFn(next); err != nil {
				return false, fmt.Errorf("persist profile override detach: %w", err)
			}
			s.publish(next)
			return false, nil
		}
	}
	next.Profiles[pPos].Overrides = append(list, overrideID)
	attached = true
	if err := s.writeIndexFn(next); err != nil {
		return false, fmt.Errorf("persist profile override attach: %w", err)
	}
	s.publish(next)
	return attached, nil
}

// MoveOverride shifts an override by delta (-1 up, +1 down) in execution order.
func (s *Store) MoveOverride(ctx context.Context, id string, delta int) (int, error) {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	if err := contextError(ctx); err != nil {
		return -1, err
	}
	current := s.Snapshot()
	pos := overridePosition(current, id)
	if pos < 0 {
		return -1, ErrOverrideNotFound
	}
	target := pos + delta
	if target < 0 || target >= len(current.Overrides) || target == pos {
		return pos, nil
	}
	next := cloneSnapshot(current)
	next.Overrides[pos], next.Overrides[target] = next.Overrides[target], next.Overrides[pos]
	if err := s.writeIndexFn(next); err != nil {
		return -1, fmt.Errorf("persist override order: %w", err)
	}
	s.publish(next)
	return target, nil
}

// RenameOverride updates the display name of an owned override.
func (s *Store) RenameOverride(ctx context.Context, id, newName string) (OverrideEntry, error) {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	if err := contextError(ctx); err != nil {
		return OverrideEntry{}, err
	}
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return OverrideEntry{}, errors.New("override name is empty")
	}
	current := s.Snapshot()
	pos := overridePosition(current, id)
	if pos < 0 {
		return OverrideEntry{}, ErrOverrideNotFound
	}
	next := cloneSnapshot(current)
	next.Overrides[pos].Name = newName
	next.Overrides[pos].UpdatedAt = s.now().UTC()
	if err := s.writeIndexFn(next); err != nil {
		return OverrideEntry{}, fmt.Errorf("persist override rename: %w", err)
	}
	s.publish(next)
	return next.Overrides[pos], nil
}

// DeleteOverride removes an owned override and detaches it from every profile.
func (s *Store) DeleteOverride(ctx context.Context, id string) error {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	if err := contextError(ctx); err != nil {
		return err
	}
	current := s.Snapshot()
	pos := overridePosition(current, id)
	if pos < 0 {
		return ErrOverrideNotFound
	}
	ov := current.Overrides[pos]
	target := s.overridePath(ov.ID, ov.Kind)
	deleteTemp := s.overrideDeleteTempPath(ov.ID)
	if err := s.replaceFn(target, deleteTemp); err != nil {
		return fmt.Errorf("stage override deletion: %w", err)
	}

	next := cloneSnapshot(current)
	next.Overrides = append(next.Overrides[:pos:pos], next.Overrides[pos+1:]...)
	for i := range next.Profiles {
		if len(next.Profiles[i].Overrides) == 0 {
			continue
		}
		filtered := next.Profiles[i].Overrides[:0]
		for _, ref := range next.Profiles[i].Overrides {
			if ref != id {
				filtered = append(filtered, ref)
			}
		}
		if len(filtered) == 0 {
			next.Profiles[i].Overrides = nil
		} else {
			next.Profiles[i].Overrides = filtered
		}
	}

	if err := s.writeIndexFn(next); err != nil {
		rollbackErr := s.replaceFn(deleteTemp, target)
		if rollbackErr != nil {
			return fmt.Errorf("persist override deletion: %w; rollback override: %v", err, rollbackErr)
		}
		return fmt.Errorf("persist override deletion: %w", err)
	}

	s.publish(next)
	if err := os.Remove(deleteTemp); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("override deleted; cleanup deferred: %w", err)
	}
	return nil
}
