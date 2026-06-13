# Development

```bash
cp config.example.toml config.toml
mkdir -p /tmp/litecode-workspace
go run ./cmd/litecode --config config.toml --workspace /tmp/litecode-workspace
```

In another terminal:

```bash
cd web
npm ci
npm run dev
```

Run checks:

```bash
make frontend
make test
make build
```
