package search

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"litecode/internal/index"
	"litecode/internal/security"
	"litecode/internal/workspace"
)

type Options struct {
	Query         string   `json:"query"`
	Path          string   `json:"path"`
	CaseSensitive bool     `json:"caseSensitive"`
	WholeWord     bool     `json:"wholeWord"`
	Include       []string `json:"include"`
	Exclude       []string `json:"exclude"`
}

type Result struct {
	Path    string `json:"path"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Preview string `json:"preview"`
}

type Response struct {
	Results   []Result `json:"results"`
	Truncated bool     `json:"truncated"`
}

type Service struct {
	Resolver      security.Resolver
	GlobalExclude []string
	MaxResults    int
	MaxFileSize   int64
	Concurrency   int
	CaseSensitive bool
}

func (s Service) Search(ctx context.Context, opt Options) (Response, error) {
	if strings.TrimSpace(opt.Query) == "" {
		return Response{}, nil
	}
	baseRel, baseFull, err := s.Resolver.Resolve(opt.Path)
	if err != nil {
		return Response{}, err
	}
	files := make(chan string)
	results := make(chan Result)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	workers := s.Concurrency
	if workers <= 0 {
		workers = 1
	}
	for n := 0; n < workers; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for full := range files {
				for _, r := range s.searchFile(ctx, full, opt) {
					select {
					case results <- r:
					case <-ctx.Done():
						return
					}
				}
			}
		}()
	}
	go func() {
		defer close(files)
		filepath.WalkDir(baseFull, func(full string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}
			rel, _ := filepath.Rel(s.Resolver.Root, full)
			rel = filepath.ToSlash(rel)
			if rel == "." {
				rel = baseRel
			}
			if d.IsDir() {
				if rel != "" && index.IsExcluded(rel, s.GlobalExclude) {
					return filepath.SkipDir
				}
				return nil
			}
			if index.IsExcluded(rel, s.GlobalExclude) || !includeMatch(rel, opt.Include) || excludeMatch(rel, opt.Exclude) {
				return nil
			}
			info, err := d.Info()
			if err != nil || info.Size() > s.MaxFileSize {
				return nil
			}
			select {
			case files <- full:
			case <-ctx.Done():
			}
			return nil
		})
	}()
	go func() {
		wg.Wait()
		close(results)
	}()
	var resp Response
	for r := range results {
		resp.Results = append(resp.Results, r)
		if len(resp.Results) >= s.MaxResults {
			resp.Truncated = true
			cancel()
			break
		}
	}
	for range results {
	}
	return resp, nil
}

func (s Service) searchFile(ctx context.Context, full string, opt Options) []Result {
	b, err := os.ReadFile(full)
	if err != nil || workspace.IsBinary(b) {
		return nil
	}
	rel, _ := filepath.Rel(s.Resolver.Root, full)
	rel = filepath.ToSlash(rel)
	query := opt.Query
	caseSensitive := opt.CaseSensitive || s.CaseSensitive
	if !caseSensitive {
		query = strings.ToLower(query)
	}
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 4096), 1024*1024)
	var out []Result
	lineNo := 0
	for sc.Scan() {
		select {
		case <-ctx.Done():
			return out
		default:
		}
		lineNo++
		line := sc.Text()
		hay := line
		if !caseSensitive {
			hay = strings.ToLower(hay)
		}
		col := strings.Index(hay, query)
		if col < 0 || (opt.WholeWord && !wholeWord(hay, col, len(query))) {
			continue
		}
		out = append(out, Result{Path: rel, Line: lineNo, Column: col + 1, Preview: truncate(line, 240)})
	}
	return out
}

func includeMatch(path string, globs []string) bool {
	if len(globs) == 0 {
		return true
	}
	for _, g := range globs {
		ok, _ := filepath.Match(g, filepath.Base(path))
		if ok {
			return true
		}
	}
	return false
}

func excludeMatch(path string, globs []string) bool {
	for _, g := range globs {
		ok, _ := filepath.Match(g, filepath.Base(path))
		if ok {
			return true
		}
	}
	return false
}

func wholeWord(s string, pos, length int) bool {
	before := pos == 0 || !isWord(s[pos-1])
	afterPos := pos + length
	after := afterPos >= len(s) || !isWord(s[afterPos])
	return before && after
}

func isWord(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
