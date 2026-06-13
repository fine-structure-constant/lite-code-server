# Configuration

Use `--config` to load TOML, then `--workspace` and `--listen` to override those fields.

Important fields:

- `listen`: loopback `host:port`. Non-loopback addresses are rejected.
- `workspace`: absolute or relative path to an existing directory.
- `refresh_interval`: duration for periodic reconcile.
- `max_open_file_size`: maximum text file size opened by the editor.
- `max_preview_file_size`: maximum image preview size.
- `follow_symlinks`: defaults false.
- `exclude`: directory or file names ignored by indexing and search.
- `[search]`: result, file-size, concurrency and case defaults.
- `[watch]`: fsnotify and periodic reconcile switches.
