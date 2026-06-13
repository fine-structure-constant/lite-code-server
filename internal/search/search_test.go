package search

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"litecode/internal/security"
)

func newSearch(t *testing.T) Service {
	t.Helper()
	root := t.TempDir()
	r, err := security.NewResolver(root, false)
	if err != nil {
		t.Fatal(err)
	}
	return Service{Resolver: r, GlobalExclude: []string{"vendor"}, MaxResults: 2, MaxFileSize: 1024, Concurrency: 2}
}

func TestTextSearch(t *testing.T) {
	s := newSearch(t)
	os.WriteFile(filepath.Join(s.Resolver.Root, "a.go"), []byte("package main\nListenAndServe()\n"), 0644)
	resp, err := s.Search(context.Background(), Options{Query: "ListenAndServe"})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Results) != 1 || resp.Results[0].Line != 2 {
		t.Fatalf("unexpected results: %+v", resp.Results)
	}
}

func TestBinarySearchSkipped(t *testing.T) {
	s := newSearch(t)
	os.WriteFile(filepath.Join(s.Resolver.Root, "bin"), []byte{0, 1, 2, 'x'}, 0644)
	resp, err := s.Search(context.Background(), Options{Query: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Results) != 0 {
		t.Fatalf("binary file was searched: %+v", resp.Results)
	}
}

func TestExcludeAndMaxResults(t *testing.T) {
	s := newSearch(t)
	os.Mkdir(filepath.Join(s.Resolver.Root, "vendor"), 0755)
	os.WriteFile(filepath.Join(s.Resolver.Root, "vendor", "x.go"), []byte("needle"), 0644)
	os.WriteFile(filepath.Join(s.Resolver.Root, "a.txt"), []byte("needle\nneedle\nneedle"), 0644)
	resp, err := s.Search(context.Background(), Options{Query: "needle"})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Results) != 2 || !resp.Truncated {
		t.Fatalf("expected max results truncation, got %+v", resp)
	}
	for _, r := range resp.Results {
		if r.Path == "vendor/x.go" {
			t.Fatal("excluded directory searched")
		}
	}
}
