# API

Errors use:

```json
{"error":{"code":"path_outside_workspace","message":"path resolves outside workspace"}}
```

Endpoints:

- `GET /api/workspace`
- `GET /api/tree`
- `POST /api/refresh`
- `GET /api/events`
- `GET /api/file?path=...`
- `PUT /api/file` with `{ "path": "...", "content": "...", "version": "..." }`
- `POST /api/entries` with `{ "parent": "", "name": "x.go", "type": "file" }`
- `POST /api/move` with `{ "source": "a", "destination": "b" }`
- `DELETE /api/entry` with `{ "path": "a", "recursive": false }`
- `POST /api/search`
- `GET /api/preview?path=...`

SSE events include `file.created`, `file.modified`, `file.deleted`, `file.moved`, `tree.refreshed` and `workspace.error`.
