package server

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/fsnotify/fsnotify"

	"litecode/internal/events"
	"litecode/internal/index"
)

type Watcher struct {
	w   *fsnotify.Watcher
	idx *index.Indexer
	hub *events.Hub
	log *slog.Logger
}

func NewWatcher(root string, idx *index.Indexer, hub *events.Hub, log *slog.Logger) (*Watcher, error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			_ = w.Add(path)
		}
		return nil
	})
	return &Watcher{w: w, idx: idx, hub: hub, log: log}, nil
}

func (w *Watcher) Run(ctx context.Context) {
	defer w.w.Close()
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	pending := false
	fire := func() {
		w.idx.RequestRefresh()
		w.hub.Publish(events.Event{Type: "tree.refreshed"})
		pending = false
	}
	for {
		select {
		case <-ctx.Done():
			return
		case err := <-w.w.Errors:
			if err != nil {
				w.log.Warn("watch error", "error", err)
				w.hub.Publish(events.Event{Type: "workspace.error"})
			}
		case ev := <-w.w.Events:
			if ev.Name != "" && ev.Op&(fsnotify.Create|fsnotify.Rename) != 0 {
				if info, err := os.Stat(ev.Name); err == nil && info.IsDir() {
					_ = w.w.Add(ev.Name)
				}
			}
			if !pending {
				timer.Reset(200 * time.Millisecond)
				pending = true
			}
		case <-timer.C:
			fire()
		}
	}
}
