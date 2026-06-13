package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadOverrides(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	ws := filepath.Join(dir, "ws")
	if err := os.Mkdir(ws, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, []byte(`listen="127.0.0.1:1216"
workspace="/tmp/missing"
refresh_interval="30s"
max_open_file_size=1
max_preview_file_size=1
exclude=[]
[search]
max_results=1
max_file_size=1
concurrency=1
case_sensitive=false
[watch]
enabled=true
periodic_reconcile=true
`), 0644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(cfgPath, Overrides{Workspace: ws, Listen: "127.0.0.1:1217"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Listen != "127.0.0.1:1217" || cfg.Workspace != ws {
		t.Fatalf("override failed: %+v", cfg)
	}
}

func TestRejectPublicListen(t *testing.T) {
	dir := t.TempDir()
	cfg := Default()
	cfg.Workspace = dir
	cfg.Listen = "0.0.0.0:1216"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected public listen rejection")
	}
}
