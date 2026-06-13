package main

import (
	"context"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"litecode/internal/config"
	"litecode/internal/events"
	"litecode/internal/index"
	"litecode/internal/security"
	"litecode/internal/server"
	"litecode/web"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := run(logger); err != nil {
		log.Fatal(err)
	}
}

func run(logger *slog.Logger) error {
	o, err := config.ParseFlags(os.Args[1:])
	if err != nil {
		return err
	}
	cfg, err := config.Load(o.ConfigPath, o)
	if err != nil {
		return err
	}
	resolver, err := security.NewResolver(cfg.Workspace, cfg.FollowSymlinks)
	if err != nil {
		return err
	}
	idx := index.New(resolver, cfg.Exclude)
	if err := idx.Refresh(context.Background()); err != nil {
		return err
	}
	hub := events.NewHub()
	srv := server.New(cfg, logger, resolver, idx, hub, web.Dist)
	httpSrv := &http.Server{Addr: cfg.Listen, Handler: srv.Handler(), ReadHeaderTimeout: 5 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go refreshWorker(ctx, idx, hub, logger)
	if cfg.Watch.Enabled {
		if watcher, err := server.NewWatcher(cfg.Workspace, idx, hub, logger); err == nil {
			go watcher.Run(ctx)
		} else {
			logger.Warn("watcher disabled", "error", err)
		}
	}
	if cfg.Watch.PeriodicReconcile {
		go func() {
			t := time.NewTicker(cfg.RefreshInterval)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					idx.RequestRefresh()
				}
			}
		}()
	}
	logger.Info("litecode starting", "version", config.Version, "listen", cfg.Listen, "workspace", cfg.Workspace)
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
		_ = hub.Close(shutdownCtx)
	}()
	err = httpSrv.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		logger.Info("litecode stopped")
		return nil
	}
	return err
}

func refreshWorker(ctx context.Context, idx *index.Indexer, hub *events.Hub, logger *slog.Logger) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-idx.RefreshRequests():
			if err := idx.Refresh(ctx); err != nil {
				logger.Warn("index refresh failed", "error", err)
				hub.Publish(events.Event{Type: "workspace.error"})
			} else {
				hub.Publish(events.Event{Type: "tree.refreshed"})
			}
		}
	}
}
