package workspace

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"litecode/internal/security"
)

var (
	ErrTooLarge        = errors.New("file exceeds size limit")
	ErrBinary          = errors.New("binary file cannot be opened as text")
	ErrVersionConflict = errors.New("file was modified outside this session")
	ErrExists          = errors.New("target already exists")
	ErrNotDirectory    = errors.New("target is not a directory")
)

type Service struct {
	Resolver           security.Resolver
	MaxOpenFileSize    int64
	MaxPreviewFileSize int64
}

type FileData struct {
	Path     string `json:"path"`
	Content  string `json:"content"`
	Language string `json:"language"`
	Size     int64  `json:"size"`
	Version  string `json:"version"`
}

func (s Service) ReadText(ctx context.Context, rel string) (FileData, error) {
	clean, full, err := s.Resolver.ResolveExisting(rel)
	if err != nil {
		return FileData{}, err
	}
	info, err := os.Stat(full)
	if err != nil {
		return FileData{}, err
	}
	if info.IsDir() {
		return FileData{}, ErrNotDirectory
	}
	if info.Size() > s.MaxOpenFileSize {
		return FileData{}, ErrTooLarge
	}
	f, err := os.Open(full)
	if err != nil {
		return FileData{}, err
	}
	defer f.Close()
	var buf bytes.Buffer
	limited := io.LimitReader(f, s.MaxOpenFileSize+1)
	if _, err := io.Copy(&buf, limited); err != nil {
		return FileData{}, err
	}
	if IsBinary(buf.Bytes()) {
		return FileData{}, ErrBinary
	}
	version, err := Version(full)
	if err != nil {
		return FileData{}, err
	}
	return FileData{Path: clean, Content: buf.String(), Language: Language(clean), Size: info.Size(), Version: version}, nil
}

func (s Service) SaveText(ctx context.Context, rel, content, expected string) (FileData, error) {
	clean, full, err := s.Resolver.ResolveForModify(rel)
	if err != nil {
		return FileData{}, err
	}
	if int64(len(content)) > s.MaxOpenFileSize {
		return FileData{}, ErrTooLarge
	}
	if IsBinary([]byte(content)) {
		return FileData{}, ErrBinary
	}
	if expected != "" {
		current, err := Version(full)
		if err != nil {
			return FileData{}, err
		}
		if current != expected {
			return FileData{}, ErrVersionConflict
		}
	}
	info, err := os.Stat(full)
	if err != nil {
		return FileData{}, err
	}
	if info.IsDir() {
		return FileData{}, ErrNotDirectory
	}
	mode := info.Mode().Perm()
	tmp, err := os.CreateTemp(filepath.Dir(full), "."+filepath.Base(full)+".tmp-*")
	if err != nil {
		return FileData{}, err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.WriteString(content); err != nil {
		tmp.Close()
		return FileData{}, err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return FileData{}, err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return FileData{}, err
	}
	if err := tmp.Close(); err != nil {
		return FileData{}, err
	}
	if err := os.Rename(tmpName, full); err != nil {
		return FileData{}, err
	}
	return s.ReadText(ctx, clean)
}

func (s Service) Create(parent, name, typ string) (string, error) {
	if _, err := security.CleanRelative(name); err != nil || strings.ContainsAny(name, `/\`) {
		return "", security.ErrInvalidName
	}
	parentClean, parentFull, err := s.Resolver.Resolve(parent)
	if err != nil {
		return "", err
	}
	targetRel := filepath.ToSlash(filepath.Join(parentClean, name))
	_, targetFull, err := s.Resolver.ResolveForModify(targetRel)
	if err != nil {
		return "", err
	}
	if _, err := os.Lstat(targetFull); err == nil {
		return "", ErrExists
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if info, err := os.Stat(parentFull); err != nil {
		return "", err
	} else if !info.IsDir() {
		return "", ErrNotDirectory
	}
	switch typ {
	case "file":
		f, err := os.OpenFile(targetFull, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			return "", err
		}
		return targetRel, f.Close()
	case "directory":
		return targetRel, os.Mkdir(targetFull, 0755)
	default:
		return "", fmt.Errorf("unsupported entry type %q", typ)
	}
}

func (s Service) Move(source, destination string) (string, error) {
	srcClean, srcFull, err := s.Resolver.ResolveForModify(source)
	if err != nil {
		return "", err
	}
	dstClean, dstFull, err := s.Resolver.ResolveForModify(destination)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(dstClean+"/", srcClean+"/") {
		return "", fmt.Errorf("cannot move a directory into itself")
	}
	if _, err := os.Lstat(dstFull); err == nil {
		return "", ErrExists
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if err := os.Rename(srcFull, dstFull); err != nil {
		return "", fmt.Errorf("move failed; cross-filesystem moves are not supported: %w", err)
	}
	return dstClean, nil
}

func (s Service) Delete(rel string, recursive bool) (string, error) {
	clean, full, err := s.Resolver.ResolveForModify(rel)
	if err != nil {
		return "", err
	}
	info, err := os.Lstat(full)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		if !recursive {
			return "", fmt.Errorf("recursive=true is required to delete directories")
		}
		return clean, os.RemoveAll(full)
	}
	return clean, os.Remove(full)
}

func Version(full string) (string, error) {
	info, err := os.Stat(full)
	if err != nil {
		return "", err
	}
	f, err := os.Open(full)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, io.LimitReader(f, 1<<20)); err != nil {
		return "", err
	}
	return fmt.Sprintf("%d-%d-%s", info.ModTime().UnixNano(), info.Size(), hex.EncodeToString(h.Sum(nil))[:16]), nil
}

func IsBinary(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	sample := b
	if len(sample) > 8000 {
		sample = sample[:8000]
	}
	if bytes.IndexByte(sample, 0) >= 0 {
		return true
	}
	return !utf8Like(sample)
}

func utf8Like(b []byte) bool {
	return utf8.Valid(b)
}

func Language(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".go":
		return "go"
	case ".js", ".mjs", ".cjs":
		return "javascript"
	case ".ts":
		return "typescript"
	case ".json":
		return "json"
	case ".html", ".htm":
		return "html"
	case ".css":
		return "css"
	case ".md", ".markdown":
		return "markdown"
	case ".py":
		return "python"
	case ".sh", ".bash", ".zsh":
		return "shell"
	case ".yaml", ".yml":
		return "yaml"
	case ".toml":
		return "toml"
	case ".c", ".h", ".cc", ".cpp", ".hpp":
		return "cpp"
	default:
		return "text"
	}
}

func ContentType(path string) string {
	if ct := mimeFromExt(path); ct != "" {
		return ct
	}
	return "application/octet-stream"
}

func mimeFromExt(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".bmp":
		return "image/bmp"
	default:
		return http.DetectContentType([]byte(filepath.Base(path)))
	}
}

func TextLinePreview(r io.Reader, max int) ([]string, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 4096), max)
	var out []string
	for sc.Scan() {
		out = append(out, sc.Text())
	}
	return out, sc.Err()
}

func ModTimeVersion(t time.Time, size int64) string {
	return fmt.Sprintf("%d-%d", t.UnixNano(), size)
}
