package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"litecode/internal/config"
	"litecode/internal/events"
	"litecode/internal/index"
	"litecode/internal/search"
	"litecode/internal/security"
	"litecode/internal/workspace"
)

type Server struct {
	cfg    config.Config
	log    *slog.Logger
	ws     workspace.Service
	idx    *index.Indexer
	search search.Service
	hub    *events.Hub
	static fs.FS
	mux    *http.ServeMux
}

func New(cfg config.Config, log *slog.Logger, resolver security.Resolver, idx *index.Indexer, hub *events.Hub, static fs.FS) *Server {
	s := &Server{
		cfg: cfg, log: log, idx: idx, hub: hub, static: static,
		ws:     workspace.Service{Resolver: resolver, MaxOpenFileSize: cfg.MaxOpenFileSize, MaxPreviewFileSize: cfg.MaxPreviewFileSize},
		search: search.Service{Resolver: resolver, GlobalExclude: cfg.Exclude, MaxResults: cfg.Search.MaxResults, MaxFileSize: cfg.Search.MaxFileSize, Concurrency: cfg.Search.Concurrency, CaseSensitive: cfg.Search.CaseSensitive},
		mux:    http.NewServeMux(),
	}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler { return s.mux }

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/workspace", s.handleWorkspace)
	s.mux.HandleFunc("GET /api/tree", s.handleTree)
	s.mux.HandleFunc("POST /api/refresh", s.secure(s.handleRefresh))
	s.mux.HandleFunc("GET /api/events", s.hub.ServeHTTP)
	s.mux.HandleFunc("GET /api/file", s.handleReadFile)
	s.mux.HandleFunc("PUT /api/file", s.secure(s.handleSaveFile))
	s.mux.HandleFunc("POST /api/entries", s.secure(s.handleCreate))
	s.mux.HandleFunc("POST /api/move", s.secure(s.handleMove))
	s.mux.HandleFunc("DELETE /api/entry", s.secure(s.handleDelete))
	s.mux.HandleFunc("POST /api/search", s.secure(s.handleSearch))
	s.mux.HandleFunc("GET /api/preview", s.handlePreview)
	sub, _ := fs.Sub(s.static, "dist")
	s.mux.Handle("/", http.FileServer(http.FS(sub)))
}

func (s *Server) secure(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := security.CheckSameOrigin(r); err != nil {
			writeError(w, http.StatusForbidden, "forbidden", err.Error())
			return
		}
		next(w, r)
	}
}

func (s *Server) handleWorkspace(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"name": filepath.Base(s.cfg.Workspace), "root": filepath.Base(s.cfg.Workspace), "readonly": false, "version": config.Version,
		"limits": map[string]any{"maxOpenFileSize": s.cfg.MaxOpenFileSize, "maxPreviewFileSize": s.cfg.MaxPreviewFileSize},
	})
}

func (s *Server) handleTree(w http.ResponseWriter, r *http.Request) {
	t, err := s.idx.Snapshot(r.Context())
	if err != nil {
		s.respondErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	if err := s.idx.Refresh(r.Context()); err != nil {
		s.respondErr(w, err)
		return
	}
	s.hub.Publish(events.Event{Type: "tree.refreshed"})
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleReadFile(w http.ResponseWriter, r *http.Request) {
	data, err := s.ws.ReadText(r.Context(), r.URL.Query().Get("path"))
	if err != nil {
		s.respondErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func (s *Server) handleSaveFile(w http.ResponseWriter, r *http.Request) {
	var req struct{ Path, Content, Version string }
	if !decode(w, r, &req) {
		return
	}
	data, err := s.ws.SaveText(r.Context(), req.Path, req.Content, req.Version)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	s.idx.RequestRefresh()
	s.hub.Publish(events.Event{Type: "file.modified", Path: data.Path})
	writeJSON(w, http.StatusOK, data)
}

func (s *Server) handleCreate(w http.ResponseWriter, r *http.Request) {
	var req struct{ Parent, Name, Type string }
	if !decode(w, r, &req) {
		return
	}
	p, err := s.ws.Create(req.Parent, req.Name, req.Type)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	s.idx.RequestRefresh()
	s.hub.Publish(events.Event{Type: "file.created", Path: p})
	writeJSON(w, http.StatusCreated, map[string]string{"path": p})
}

func (s *Server) handleMove(w http.ResponseWriter, r *http.Request) {
	var req struct{ Source, Destination string }
	if !decode(w, r, &req) {
		return
	}
	p, err := s.ws.Move(req.Source, req.Destination)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	s.idx.RequestRefresh()
	s.hub.Publish(events.Event{Type: "file.moved", Path: p})
	writeJSON(w, http.StatusOK, map[string]string{"path": p})
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path      string `json:"path"`
		Recursive bool   `json:"recursive"`
	}
	if !decode(w, r, &req) {
		return
	}
	p, err := s.ws.Delete(req.Path, req.Recursive)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	s.idx.RequestRefresh()
	s.hub.Publish(events.Event{Type: "file.deleted", Path: p})
	writeJSON(w, http.StatusOK, map[string]string{"path": p})
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	var req search.Options
	if !decode(w, r, &req) {
		return
	}
	resp, err := s.search.Search(r.Context(), req)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	clean, full, err := s.ws.Resolver.ResolveExisting(r.URL.Query().Get("path"))
	if err != nil {
		s.respondErr(w, err)
		return
	}
	info, err := os.Stat(full)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	if info.Size() > s.cfg.MaxPreviewFileSize {
		s.respondErr(w, workspace.ErrTooLarge)
		return
	}
	if !isImage(clean) {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_type", "preview type is not supported")
		return
	}
	w.Header().Set("Content-Type", workspace.ContentType(clean))
	http.ServeFile(w, r, full)
}

func isImage(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp":
		return true
	default:
		return false
	}
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 16<<20))
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "bad_json", "invalid JSON request")
		return false
	}
	return true
}

func (s *Server) respondErr(w http.ResponseWriter, err error) {
	status, code := http.StatusInternalServerError, "internal_error"
	switch {
	case errors.Is(err, security.ErrOutside):
		status, code = http.StatusBadRequest, "path_outside_workspace"
	case errors.Is(err, security.ErrRootOperation):
		status, code = http.StatusBadRequest, "root_operation_forbidden"
	case errors.Is(err, security.ErrInvalidName):
		status, code = http.StatusBadRequest, "invalid_name"
	case errors.Is(err, security.ErrSymlink):
		status, code = http.StatusForbidden, "symlink_forbidden"
	case errors.Is(err, workspace.ErrTooLarge):
		status, code = http.StatusRequestEntityTooLarge, "file_too_large"
	case errors.Is(err, workspace.ErrBinary):
		status, code = http.StatusUnsupportedMediaType, "binary_file"
	case errors.Is(err, workspace.ErrVersionConflict):
		status, code = http.StatusConflict, "version_conflict"
	case errors.Is(err, workspace.ErrExists):
		status, code = http.StatusConflict, "target_exists"
	case errors.Is(err, os.ErrNotExist):
		status, code = http.StatusNotFound, "not_found"
	}
	if status >= 500 {
		s.log.Error("request failed", "error", err)
	}
	writeError(w, status, code, err.Error())
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": msg}})
}

func RunRefreshLoop(ctx context.Context, idx *index.Indexer, hub *events.Hub, interval <-chan struct{}) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-interval:
			if err := idx.Refresh(ctx); err == nil {
				hub.Publish(events.Event{Type: "tree.refreshed"})
			}
		}
	}
}

func Periodic(ctx context.Context, d <-chan struct{}, fn func(context.Context) error) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-d:
			_ = fn(ctx)
		}
	}
}

func ErrorMessage(err error) string {
	if err == nil {
		return ""
	}
	return fmt.Sprintf("%v", err)
}
