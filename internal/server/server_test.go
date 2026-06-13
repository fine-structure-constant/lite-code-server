package server

import (
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"litecode/internal/config"
	"litecode/internal/events"
	"litecode/internal/index"
	"litecode/internal/security"
)

func TestAPIErrorFormat(t *testing.T) {
	root := t.TempDir()
	cfg := config.Default()
	cfg.Workspace = root
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	r, _ := security.NewResolver(root, false)
	idx := index.New(r, nil)
	if err := idx.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	var static fs.FS = fstest.MapFS{"dist/index.html": {Data: []byte("ok")}}
	srv := New(cfg, slog.New(slog.NewTextHandler(os.Stdout, nil)), r, idx, events.NewHub(), static)
	req := httptest.NewRequest(http.MethodGet, "/api/file?path=../x", nil)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest || !strings.Contains(rr.Body.String(), `"error"`) || !strings.Contains(rr.Body.String(), "path_outside_workspace") {
		t.Fatalf("bad error response: %d %s", rr.Code, rr.Body.String())
	}
}
