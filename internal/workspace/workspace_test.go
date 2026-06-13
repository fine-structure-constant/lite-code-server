package workspace

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"litecode/internal/security"
)

func newSvc(t *testing.T) Service {
	t.Helper()
	r, err := security.NewResolver(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	return Service{Resolver: r, MaxOpenFileSize: 1 << 20, MaxPreviewFileSize: 1 << 20}
}

func TestPathTraversalBlocked(t *testing.T) {
	s := newSvc(t)
	if _, _, err := s.Resolver.Resolve("../x"); !errors.Is(err, security.ErrOutside) {
		t.Fatalf("expected outside error, got %v", err)
	}
}

func TestSymlinkEscapeBlocked(t *testing.T) {
	s := newSvc(t)
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret"), []byte("no"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(s.Resolver.Root, "link")); err != nil {
		t.Skip(err)
	}
	if _, err := s.ReadText(context.Background(), "link/secret"); !errors.Is(err, security.ErrSymlink) {
		t.Fatalf("expected symlink error, got %v", err)
	}
}

func TestCreateFileAndDirectory(t *testing.T) {
	s := newSvc(t)
	if _, err := s.Create("", "dir", "directory"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create("dir", "a.go", "file"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(s.Resolver.Root, "dir", "a.go")); err != nil {
		t.Fatal(err)
	}
}

func TestReadAndAtomicSave(t *testing.T) {
	s := newSvc(t)
	path := filepath.Join(s.Resolver.Root, "a.txt")
	if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	data, err := s.ReadText(context.Background(), "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	saved, err := s.SaveText(context.Background(), "a.txt", "new", data.Version)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Content != "new" {
		t.Fatalf("unexpected content: %q", saved.Content)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0600 {
		t.Fatalf("permissions not preserved: %v", info.Mode().Perm())
	}
}

func TestVersionConflict(t *testing.T) {
	s := newSvc(t)
	path := filepath.Join(s.Resolver.Root, "a.txt")
	os.WriteFile(path, []byte("old"), 0644)
	data, _ := s.ReadText(context.Background(), "a.txt")
	os.WriteFile(path, []byte("external"), 0644)
	if _, err := s.SaveText(context.Background(), "a.txt", "mine", data.Version); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("expected conflict, got %v", err)
	}
}

func TestMoveAndMoveIntoSelfBlocked(t *testing.T) {
	s := newSvc(t)
	if _, err := s.Create("", "dir", "directory"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create("dir", "child", "directory"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create("", "a.txt", "file"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Move("a.txt", "dir/a.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Move("dir", "dir/child/dir"); err == nil {
		t.Fatal("expected move into self failure")
	}
}

func TestDeleteRestrictions(t *testing.T) {
	s := newSvc(t)
	if _, err := s.Delete("", true); !errors.Is(err, security.ErrRootOperation) {
		t.Fatalf("expected root operation error, got %v", err)
	}
	if _, err := s.Create("", "dir", "directory"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Delete("dir", false); err == nil {
		t.Fatal("expected recursive required")
	}
}
