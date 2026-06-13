package security

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

var (
	ErrRootOperation = errors.New("operation on workspace root is not allowed")
	ErrOutside       = errors.New("path resolves outside workspace")
	ErrInvalidName   = errors.New("path contains an invalid name")
	ErrSymlink       = errors.New("symbolic links are not followed")
)

type Resolver struct {
	Root           string
	FollowSymlinks bool
}

func NewResolver(root string, follow bool) (Resolver, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return Resolver{}, err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return Resolver{}, err
	}
	return Resolver{Root: real, FollowSymlinks: follow}, nil
}

func CleanRelative(p string) (string, error) {
	p = strings.ReplaceAll(p, "\\", "/")
	p = strings.TrimSpace(p)
	if p == "" || p == "." || p == "/" {
		return "", nil
	}
	if strings.HasPrefix(p, "/") || filepath.IsAbs(p) {
		return "", ErrOutside
	}
	clean := filepath.Clean(p)
	if clean == "." {
		return "", nil
	}
	if strings.HasPrefix(clean, ".."+string(os.PathSeparator)) || clean == ".." {
		return "", ErrOutside
	}
	parts := strings.Split(clean, string(os.PathSeparator))
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || strings.ContainsRune(part, 0) {
			return "", ErrInvalidName
		}
		if runtime.GOOS == "windows" && strings.ContainsAny(part, `<>:"|?*`) {
			return "", ErrInvalidName
		}
	}
	return filepath.ToSlash(clean), nil
}

func (r Resolver) Resolve(rel string) (string, string, error) {
	clean, err := CleanRelative(rel)
	if err != nil {
		return "", "", err
	}
	full := filepath.Join(r.Root, filepath.FromSlash(clean))
	if err := r.ensureInside(full); err != nil {
		return "", "", err
	}
	if !r.FollowSymlinks {
		if err := r.rejectSymlinkInPath(clean); err != nil {
			return "", "", err
		}
		return clean, full, nil
	}
	if real, err := filepath.EvalSymlinks(full); err == nil {
		if err := r.ensureInside(real); err != nil {
			return "", "", err
		}
	}
	return clean, full, nil
}

func (r Resolver) ResolveExisting(rel string) (string, string, error) {
	clean, full, err := r.Resolve(rel)
	if err != nil {
		return "", "", err
	}
	if !r.FollowSymlinks {
		info, err := os.Lstat(full)
		if err != nil {
			return "", "", err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", "", ErrSymlink
		}
	}
	return clean, full, nil
}

func (r Resolver) ResolveForModify(rel string) (string, string, error) {
	clean, full, err := r.Resolve(rel)
	if err != nil {
		return "", "", err
	}
	if clean == "" {
		return "", "", ErrRootOperation
	}
	return clean, full, nil
}

func (r Resolver) ensureInside(full string) error {
	rel, err := filepath.Rel(r.Root, full)
	if err != nil {
		return err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
		return ErrOutside
	}
	return nil
}

func (r Resolver) rejectSymlinkInPath(clean string) error {
	if clean == "" {
		return nil
	}
	cur := r.Root
	for _, part := range strings.Split(filepath.FromSlash(clean), string(os.PathSeparator)) {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return ErrSymlink
		}
	}
	return nil
}

func CheckSameOrigin(r *http.Request) error {
	if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return nil
	}
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		return fmt.Errorf("content-type must be application/json")
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
		return fmt.Errorf("cross-site requests are not allowed")
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return nil
	}
	host := "http://" + r.Host
	if r.TLS != nil {
		host = "https://" + r.Host
	}
	if origin != host {
		return fmt.Errorf("origin %q is not allowed", origin)
	}
	return nil
}
