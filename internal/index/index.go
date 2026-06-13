package index

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"litecode/internal/security"
)

type Node struct {
	Name         string `json:"name"`
	RelativePath string `json:"relativePath"`
	Type         string `json:"type"`
	Size         int64  `json:"size"`
	ModifiedTime string `json:"modifiedTime"`
	Children     []Node `json:"children,omitempty"`
}

type Tree struct {
	Root        Node      `json:"root"`
	GeneratedAt time.Time `json:"generatedAt"`
}

type Indexer struct {
	resolver security.Resolver
	exclude  map[string]struct{}
	mu       sync.RWMutex
	tree     Tree
	refresh  chan struct{}
}

func New(resolver security.Resolver, exclude []string) *Indexer {
	m := map[string]struct{}{}
	for _, e := range exclude {
		if e != "" {
			m[e] = struct{}{}
		}
	}
	return &Indexer{resolver: resolver, exclude: m, refresh: make(chan struct{}, 1)}
}

func (i *Indexer) Snapshot(ctx context.Context) (*Tree, error) {
	i.mu.RLock()
	defer i.mu.RUnlock()
	t := i.tree
	return &t, nil
}

func (i *Indexer) Refresh(ctx context.Context) error {
	root, err := i.scan(ctx, "", i.resolver.Root)
	if err != nil {
		return err
	}
	i.mu.Lock()
	i.tree = Tree{Root: root, GeneratedAt: time.Now().UTC()}
	i.mu.Unlock()
	return nil
}

func (i *Indexer) RequestRefresh() {
	select {
	case i.refresh <- struct{}{}:
	default:
	}
}

func (i *Indexer) RefreshRequests() <-chan struct{} { return i.refresh }

func (i *Indexer) scan(ctx context.Context, rel, full string) (Node, error) {
	select {
	case <-ctx.Done():
		return Node{}, ctx.Err()
	default:
	}
	info, err := os.Lstat(full)
	if err != nil {
		return Node{}, err
	}
	typ := "file"
	if info.IsDir() {
		typ = "directory"
	} else if info.Mode()&os.ModeSymlink != 0 {
		typ = "symlink"
	}
	n := Node{Name: filepath.Base(full), RelativePath: filepath.ToSlash(rel), Type: typ, Size: info.Size(), ModifiedTime: info.ModTime().UTC().Format(time.RFC3339Nano)}
	if rel == "" {
		n.Name = filepath.Base(i.resolver.Root)
	}
	if typ != "directory" {
		return n, nil
	}
	entries, err := os.ReadDir(full)
	if err != nil {
		return n, nil
	}
	for _, entry := range entries {
		if _, ok := i.exclude[entry.Name()]; ok {
			continue
		}
		childRel := filepath.ToSlash(filepath.Join(rel, entry.Name()))
		childFull := filepath.Join(full, entry.Name())
		child, err := i.scan(ctx, childRel, childFull)
		if err == nil {
			n.Children = append(n.Children, child)
		}
	}
	sort.Slice(n.Children, func(a, b int) bool {
		x, y := n.Children[a], n.Children[b]
		if x.Type != y.Type {
			return x.Type == "directory"
		}
		return strings.ToLower(x.Name) < strings.ToLower(y.Name)
	})
	return n, nil
}

func IsExcluded(path string, excludes []string) bool {
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		for _, ex := range excludes {
			if part == ex {
				return true
			}
		}
	}
	return false
}
