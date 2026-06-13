.PHONY: frontend build test dev clean

frontend:
	cd web && npm ci && npm run build

build:
	go build -buildvcs=false -o bin/litecode ./cmd/litecode

test:
	go test ./...

dev:
	go run ./cmd/litecode --config config.toml

clean:
	rm -rf bin web/dist
