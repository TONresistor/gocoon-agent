package permissions

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"github.com/gofrs/flock"
)

type Registry struct {
	effective map[string]Permission
	warnings  []string
}

func NewFromDefaults() *Registry {
	return &Registry{effective: cloneDefaults()}
}

func Load(path string) (*Registry, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return NewFromDefaults(), nil
		}
		return nil, fmt.Errorf("permissions: read %s: %w", path, err)
	}
	var f file
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("permissions: parse %s: %w", path, err)
	}
	f, err = migrate(f)
	if err != nil {
		return nil, err
	}
	effective, warnings, err := mergeOverrides(Defaults, f.Tools)
	if err != nil {
		return nil, err
	}
	return &Registry{effective: effective, warnings: warnings}, nil
}

func (r *Registry) Warnings() []string {
	out := make([]string, len(r.warnings))
	copy(out, r.warnings)
	return out
}

func (r *Registry) Allows(toolName string, ctx Context) bool {
	if ctx.OnlyTool != "" && toolName != ctx.OnlyTool {
		return false
	}
	p, ok := r.effective[toolName]
	if !ok {
		return false
	}
	return p.Allows(ctx)
}

func (r *Registry) Effective(toolName string) (Permission, bool) {
	p, ok := r.effective[toolName]
	return p, ok
}

func (r *Registry) AllowedNames(ctx Context, candidates []string) []string {
	out := make([]string, 0, len(candidates))
	for _, name := range candidates {
		if r.Allows(name, ctx) {
			out = append(out, name)
		}
	}
	return out
}

func (r *Registry) All() []struct {
	Name string
	Perm Permission
} {
	names := make([]string, 0, len(r.effective))
	for n := range r.effective {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]struct {
		Name string
		Perm Permission
	}, 0, len(names))
	for _, n := range names {
		out = append(out, struct {
			Name string
			Perm Permission
		}{Name: n, Perm: r.effective[n]})
	}
	return out
}

func (r *Registry) Save(path string) error {
	fileLock := flock.New(path + ".lock")
	locked, err := fileLock.TryLock()
	if err != nil {
		return fmt.Errorf("permissions: lock: %w", err)
	}
	if !locked {
		return errors.New("permissions: another gocoon-agent process is changing tools.json")
	}
	defer func() { _ = fileLock.Unlock() }()

	overrides := make(map[string]json.RawMessage)
	for name, eff := range r.effective {
		base, ok := Defaults[name]
		if !ok {

			continue
		}
		diff := eff.Diff(base)
		if len(diff) == 0 {
			continue
		}
		b, err := json.Marshal(diff)
		if err != nil {
			return fmt.Errorf("permissions: marshal override %q: %w", name, err)
		}
		overrides[name] = b
	}
	out := file{SchemaVersion: CurrentSchemaVersion, Tools: overrides}
	body, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return fmt.Errorf("permissions: marshal file: %w", err)
	}
	body = append(body, '\n')
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("permissions: mkdir %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".tools.json.*")
	if err != nil {
		return fmt.Errorf("permissions: tempfile in %s: %w", dir, err)
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }
	if _, err := tmp.Write(body); err != nil {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("permissions: write temp: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("permissions: fsync temp: %w", err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return fmt.Errorf("permissions: close temp: %w", err)
	}
	if err := os.Chmod(tmpName, 0o600); err != nil {
		cleanup()
		return fmt.Errorf("permissions: chmod temp: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		cleanup()
		return fmt.Errorf("permissions: rename temp → %s: %w", path, err)
	}
	return nil
}

func (r *Registry) Set(toolName string, p Permission) error {
	if _, ok := Defaults[toolName]; !ok {
		return fmt.Errorf("permissions: unknown tool %q", toolName)
	}
	if err := validateSafetyInvariant(toolName, p); err != nil {
		return err
	}
	r.effective[toolName] = p
	return nil
}

func (r *Registry) Reset(toolName string) error {
	d, ok := Defaults[toolName]
	if !ok {
		return fmt.Errorf("permissions: unknown tool %q", toolName)
	}
	r.effective[toolName] = d
	return nil
}

func cloneDefaults() map[string]Permission {
	out := make(map[string]Permission, len(Defaults))
	for k, v := range Defaults {
		out[k] = v
	}
	return out
}

func mergeOverrides(defaults map[string]Permission, overrides map[string]json.RawMessage) (map[string]Permission, []string, error) {
	eff := make(map[string]Permission, len(defaults))
	for k, v := range defaults {
		eff[k] = v
	}
	if len(overrides) == 0 {
		return eff, nil, nil
	}
	var warnings []string

	type patch struct {
		Enabled *bool  `json:"enabled,omitempty"`
		Admin   *Where `json:"admin,omitempty"`
		Trusted *Where `json:"trusted,omitempty"`
		Anyone  *Where `json:"anyone,omitempty"`
	}

	names := make([]string, 0, len(overrides))
	for n := range overrides {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		raw := overrides[name]
		base, exists := eff[name]
		if !exists {
			warnings = append(warnings, fmt.Sprintf("override for unknown tool %q ignored (tool removed?)", name))
			continue
		}
		var p patch
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, warnings, fmt.Errorf("permissions: override %q: %w", name, err)
		}
		if p.Enabled != nil {
			base.Enabled = *p.Enabled
		}
		if p.Admin != nil {
			base.Admin = *p.Admin
		}
		if p.Trusted != nil {
			base.Trusted = *p.Trusted
		}
		if p.Anyone != nil {
			base.Anyone = *p.Anyone
		}
		if err := validateSafetyInvariant(name, base); err != nil {
			return nil, warnings, err
		}
		eff[name] = base
	}
	return eff, warnings, nil
}

func validateSafetyInvariant(toolName string, p Permission) error {
	if !IsOwnerDMOnly(toolName) {
		return nil
	}
	if p.Admin != WhereDM || p.Trusted != 0 || p.Anyone != 0 {
		return fmt.Errorf("permissions: tool %q is locked to owner DM", toolName)
	}
	return nil
}
