# LiteCode

LiteCode is a lightweight remote workspace file manager and code editor for low-memory Linux hosts. It listens only on loopback and is intended to be reached through SSH port forwarding.

## Features

- Workspace file tree with create, move, delete and refresh.
- Text editing with CodeMirror 6 and conflict-safe saves.
- Image preview for PNG, JPEG, GIF, WebP and BMP.
- Pure Go workspace search.
- fsnotify-backed change notifications over SSE.
- Bash and PowerShell SSH tunnel helpers.
- systemd deployment example.

## Non-goals

No web terminal, Git UI, LSP server, debugger, code execution, user accounts, public exposure, database, upload feature, extension marketplace or Monaco Editor.

## Build

```bash
cd web
npm ci
npm run typecheck
npm run build

cd ..
go test ./...
go build -o bin/litecode ./cmd/litecode
```

## Configure And Run

```bash
cp config.example.toml config.toml
mkdir -p /tmp/test-workspace
./bin/litecode --config config.toml --workspace /tmp/test-workspace
```

`listen` must be a loopback address such as `127.0.0.1:1216`.

## SSH Forwarding

```bash
scripts/connect.sh --host example.com --user rocky --local-port 1216 --remote-port 1216 --open
```

PowerShell:

```powershell
scripts/connect.ps1 -HostName example.com -User rocky -Open
```

With `~/.ssh/config`, use the host alias as `--host` or `-HostName`.

## systemd

Edit `deploy/litecode.service` for your user, install path, config path and workspace path, then:

```bash
sudo cp deploy/litecode.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now litecode
sudo systemctl status litecode
```

## Known Limits

The first release is a file editor, not a full IDE. It rejects public listen addresses, does not follow symlinks by default, skips large or binary files, and keeps no server-side text cache.
