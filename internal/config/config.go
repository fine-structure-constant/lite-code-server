package config

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/BurntSushi/toml"
)

const Version = "0.1.0"

type Config struct {
	Listen             string        `toml:"listen"`
	Workspace          string        `toml:"workspace"`
	RefreshIntervalRaw string        `toml:"refresh_interval"`
	RefreshInterval    time.Duration `toml:"-"`
	MaxOpenFileSize    int64         `toml:"max_open_file_size"`
	MaxPreviewFileSize int64         `toml:"max_preview_file_size"`
	FollowSymlinks     bool          `toml:"follow_symlinks"`
	Exclude            []string      `toml:"exclude"`
	Search             SearchConfig  `toml:"search"`
	Watch              WatchConfig   `toml:"watch"`
}

type SearchConfig struct {
	MaxResults    int   `toml:"max_results"`
	MaxFileSize   int64 `toml:"max_file_size"`
	Concurrency   int   `toml:"concurrency"`
	CaseSensitive bool  `toml:"case_sensitive"`
}

type WatchConfig struct {
	Enabled           bool `toml:"enabled"`
	PeriodicReconcile bool `toml:"periodic_reconcile"`
}

type Overrides struct {
	ConfigPath string
	Workspace  string
	Listen     string
}

func ParseFlags(args []string) (Overrides, error) {
	fs := flag.NewFlagSet("litecode", flag.ContinueOnError)
	var o Overrides
	fs.StringVar(&o.ConfigPath, "config", "", "path to TOML config")
	fs.StringVar(&o.Workspace, "workspace", "", "workspace override")
	fs.StringVar(&o.Listen, "listen", "", "listen address override")
	return o, fs.Parse(args)
}

func Load(path string, o Overrides) (Config, error) {
	cfg := Default()
	if path != "" {
		if _, err := toml.DecodeFile(path, &cfg); err != nil {
			return Config{}, fmt.Errorf("load config: %w", err)
		}
	}
	if o.Workspace != "" {
		cfg.Workspace = o.Workspace
	}
	if o.Listen != "" {
		cfg.Listen = o.Listen
	}
	return cfg, cfg.Validate()
}

func Default() Config {
	return Config{
		Listen:             "127.0.0.1:1216",
		Workspace:          "",
		RefreshIntervalRaw: "60s",
		MaxOpenFileSize:    4 << 20,
		MaxPreviewFileSize: 20 << 20,
		Exclude:            []string{".git", "node_modules", "vendor", "dist", "build", ".idea", ".vscode"},
		Search: SearchConfig{
			MaxResults: 1000, MaxFileSize: 2 << 20, Concurrency: 4,
		},
		Watch: WatchConfig{Enabled: true, PeriodicReconcile: true},
	}
}

func (c *Config) Validate() error {
	if c.Listen == "" {
		return errors.New("listen address is required")
	}
	host, _, err := net.SplitHostPort(c.Listen)
	if err != nil {
		return fmt.Errorf("listen must be host:port: %w", err)
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("listen address %q is not loopback; this version does not support public exposure", c.Listen)
	}
	if c.Workspace == "" {
		return errors.New("workspace is required")
	}
	abs, err := filepath.Abs(c.Workspace)
	if err != nil {
		return fmt.Errorf("resolve workspace: %w", err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return fmt.Errorf("workspace is not accessible: %w", err)
	}
	if !info.IsDir() {
		return errors.New("workspace must be a directory")
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return fmt.Errorf("resolve workspace symlink: %w", err)
	}
	c.Workspace = real
	d, err := time.ParseDuration(c.RefreshIntervalRaw)
	if err != nil || d <= 0 {
		return fmt.Errorf("refresh_interval must be a positive duration")
	}
	c.RefreshInterval = d
	if c.MaxOpenFileSize <= 0 || c.MaxPreviewFileSize <= 0 {
		return errors.New("file size limits must be positive")
	}
	if c.Search.MaxResults <= 0 || c.Search.MaxFileSize <= 0 {
		return errors.New("search limits must be positive")
	}
	if c.Search.Concurrency <= 0 {
		c.Search.Concurrency = 1
	}
	return nil
}
