# Architecture

`cmd/litecode` wires configuration, logging, the indexer, watcher, SSE hub and HTTP server.

`internal/config` parses TOML and CLI overrides. `internal/security` owns path normalization, workspace containment and same-origin checks. `internal/workspace` performs file reads, atomic saves, create, move and delete. `internal/index` stores only metadata. `internal/search` streams files with a bounded worker pool. `internal/events` provides SSE fanout. `internal/server` maps HTTP APIs to those services.

Indexing starts with a full scan, ignores configured excludes and stores name, relative path, type, size and mtime. fsnotify events are debounced and trigger refresh plus SSE `tree.refreshed`.

Save flow resolves the relative path, rejects root and symlink escapes, checks the supplied version, writes a temp file in the target directory, syncs it, preserves permissions and renames it over the old file.

The frontend has a command registry for context menu actions and a viewer registry for text, image and unsupported files. Future LSP, Git or Markdown preview code should add server modules behind HTTP APIs and frontend viewers or side panels.
