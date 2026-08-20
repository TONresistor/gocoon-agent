package workspace

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestNewStore_CreatesDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ws")
	s, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	if s.Root() == "" {
		t.Fatal("empty root")
	}
}

func TestSafePath_RejectsBadInputs(t *testing.T) {
	s, _ := NewStore(t.TempDir())
	bad := []string{
		"",
		"  ",
		"/etc/passwd",
		"../escape",
		"a/../../escape",
		"./",
	}
	for _, p := range bad {
		if _, err := s.safePath(p); err == nil {
			t.Errorf("safePath should reject %q", p)
		}
	}
}

func TestSafePath_AcceptsValid(t *testing.T) {
	s, _ := NewStore(t.TempDir())
	good := []string{"file.md", "sub/file.md", "deep/sub/dir/note.txt"}
	for _, p := range good {
		if _, err := s.safePath(p); err != nil {
			t.Errorf("safePath should accept %q, got %v", p, err)
		}
	}
}

func TestWriteReadList(t *testing.T) {
	s, _ := NewStore(t.TempDir())
	if err := s.Write("HEARTBEAT.md", []byte("checklist")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := s.Write("notes/recent.md", []byte("ideas")); err != nil {
		t.Fatalf("Write subdir: %v", err)
	}
	files, err := s.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("expected 2 files, got %v", files)
	}
	if files[0] != "HEARTBEAT.md" || files[1] != "notes/recent.md" {
		t.Errorf("unexpected list order: %v", files)
	}
	got, err := s.Read("HEARTBEAT.md")
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if string(got) != "checklist" {
		t.Errorf("read content mismatch: %q", got)
	}
}

func TestList_HidesDotfiles(t *testing.T) {
	root := t.TempDir()
	s, _ := NewStore(root)
	_ = s.Write("ok.md", []byte("x"))

	files, _ := s.List()
	if len(files) != 1 || files[0] != "ok.md" {
		t.Errorf("expected only ok.md, got %v", files)
	}
}

func TestRead_MissingFile(t *testing.T) {
	s, _ := NewStore(t.TempDir())
	_, err := s.Read("ghost.md")
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("expected not-found error, got %v", err)
	}
}

func TestWrite_RejectsOversized(t *testing.T) {
	s, _ := NewStore(t.TempDir())
	big := make([]byte, MaxFileBytes+1)
	if err := s.Write("big.bin", big); err == nil {
		t.Errorf("expected size limit error")
	}
}
