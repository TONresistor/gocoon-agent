package workspace

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const MaxFileBytes = 256 * 1024

type Store struct {
	root string
}

func NewStore(root string) (*Store, error) {
	if root == "" {
		return nil, errors.New("workspace: empty root")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("workspace: abs %s: %w", root, err)
	}
	if err := os.MkdirAll(abs, 0o700); err != nil {
		return nil, fmt.Errorf("workspace: mkdir %s: %w", abs, err)
	}
	return &Store{root: abs}, nil
}

func (s *Store) Root() string { return s.root }

func (s *Store) safePath(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("workspace: empty path")
	}
	if filepath.IsAbs(raw) {
		return "", errors.New("workspace: absolute paths are not allowed")
	}
	cleaned := filepath.Clean(raw)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "..") || strings.Contains(cleaned, string(filepath.Separator)+".."+string(filepath.Separator)) {
		return "", errors.New("workspace: path traversal is not allowed")
	}
	full := filepath.Join(s.root, cleaned)
	rel, err := filepath.Rel(s.root, full)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", errors.New("workspace: path escapes workspace root")
	}
	return full, nil
}

func (s *Store) List() ([]string, error) {
	var out []string
	err := filepath.WalkDir(s.root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != s.root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			return nil
		}
		rel, err := filepath.Rel(s.root, path)
		if err != nil {
			return err
		}
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("workspace: walk: %w", err)
	}
	sort.Strings(out)
	return out, nil
}

func (s *Store) Read(path string) ([]byte, error) {
	full, err := s.safePath(path)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(full)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("workspace: file not found: %s", filepath.ToSlash(path))
	}
	if err != nil {
		return nil, fmt.Errorf("workspace: open: %w", err)
	}
	defer func() { _ = f.Close() }()
	buf := make([]byte, MaxFileBytes+1)
	n, err := f.Read(buf)
	if err != nil && !errors.Is(err, fs.ErrClosed) && n == 0 {

		if err.Error() == "EOF" {
			return nil, nil
		}
		return nil, fmt.Errorf("workspace: read: %w", err)
	}
	if n > MaxFileBytes {
		return buf[:MaxFileBytes], nil
	}
	return buf[:n], nil
}

func (s *Store) Write(path string, content []byte) error {
	if len(content) > MaxFileBytes {
		return fmt.Errorf("workspace: content exceeds %d bytes", MaxFileBytes)
	}
	full, err := s.safePath(path)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
		return fmt.Errorf("workspace: mkdir parent: %w", err)
	}
	tmp := full + ".tmp"
	if err := os.WriteFile(tmp, content, 0o600); err != nil {
		return fmt.Errorf("workspace: write tmp: %w", err)
	}
	if err := os.Rename(tmp, full); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("workspace: rename: %w", err)
	}
	return nil
}

const MediaMaxBytes = 5 * 1024 * 1024

func (s *Store) WriteMedia(path string, content []byte) error {
	if len(content) > MediaMaxBytes {
		return fmt.Errorf("workspace: media exceeds %d bytes", MediaMaxBytes)
	}
	full, err := s.safePath(path)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
		return fmt.Errorf("workspace: mkdir parent: %w", err)
	}
	tmp := full + ".tmp"
	if err := os.WriteFile(tmp, content, 0o600); err != nil {
		return fmt.Errorf("workspace: write tmp: %w", err)
	}
	if err := os.Rename(tmp, full); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("workspace: rename: %w", err)
	}
	return nil
}

func (s *Store) ReadMedia(path string) ([]byte, error) {
	full, err := s.safePath(path)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(full)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("workspace: file not found: %s", filepath.ToSlash(path))
	}
	if err != nil {
		return nil, fmt.Errorf("workspace: read: %w", err)
	}
	if len(b) > MediaMaxBytes {
		return nil, fmt.Errorf("workspace: media exceeds %d bytes", MediaMaxBytes)
	}
	return b, nil
}
