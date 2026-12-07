# GeekGameLibrary development tasks.
SHELL := /bin/sh

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: help generate migration build web test lint go-lint web-lint run web-dev clean

help:
	@echo "Targets: generate build test lint run web-dev migration clean"

# Regenerate sqlc code from internal/db/queries and internal/db/migrations.
generate:
	@./scripts/install-sqlc.sh
	./bin/sqlc generate

# Create a new goose migration: make migration name=add_users
migration:
	@test -n "$(name)" || { echo "usage: make migration name=<snake_case_name>"; exit 1; }
	go tool goose -dir internal/db/migrations create $(name) sql

# Build the frontend into web/dist (embedded by the Go binary).
web:
	cd web && npm ci && npm run build

# Static single binary with the frontend embedded: bin/ggl
build: web
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/ggl ./cmd/ggl

test:
	go test ./...

lint: go-lint web-lint

go-lint:
	go vet ./...
	@if [ -x ./bin/golangci-lint ]; then ./bin/golangci-lint run; \
	elif command -v golangci-lint >/dev/null 2>&1; then golangci-lint run; \
	else echo "golangci-lint not found, skipping (CI runs it; install from https://golangci-lint.run)"; fi

web-lint:
	cd web && npm run lint && npm run typecheck

# Development server on :8080. Needs GGL_MASTER_KEY, for example:
#   export GGL_MASTER_KEY=$(openssl rand -base64 32)
# Data goes to ./data unless GGL_DATA_DIR is set.
run:
	@test -n "$$GGL_MASTER_KEY" || { echo "GGL_MASTER_KEY is not set (generate one with: openssl rand -base64 32)"; exit 1; }
	GGL_DATA_DIR="$${GGL_DATA_DIR:-./data}" go run ./cmd/ggl

# Vite dev server with API proxy to a backend on 127.0.0.1:8080 (run `make run` too).
web-dev:
	cd web && npm run dev

clean:
	rm -rf bin/ggl
	find web/dist -mindepth 1 ! -name .gitkeep -delete
