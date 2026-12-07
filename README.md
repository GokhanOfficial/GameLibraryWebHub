# GeekGameLibrary

A self-hosted, invite-only web app that brings your Steam, Epic Games Store, GOG and Amazon Games libraries into one place and shows the pooled library of a group of friends, so you can see who owns what.

**Status: early rewrite in progress.** The Go backend and React frontend are being rebuilt from scratch. Only the foundation exists today (server, database, migrations, health check, embedded web app shell); none of the features below work yet.

## Planned features

- Invite-only accounts with local username and password sign-in, and groups of friends with a pooled library.
- Connectors for Steam, Epic Games Store, GOG and Amazon Games, with several accounts per store.
- One unified library: the same game appears once across stores, with grid and list views, search and filters.
- Group library with ownership info: who owns a game, launch links for what you own, store links for what you do not.
- Steam playtime, manual and periodic sync, an admin panel, English and Turkish UI, light and dark themes, mobile layout.

Store credentials are stored encrypted. The product is for seeing libraries, not sharing accounts.

## Quick start (Docker)

```sh
cp compose.example.yml compose.yml
cp .env.example .env
# put a fresh key into GGL_MASTER_KEY:
openssl rand -base64 32
docker compose up -d
```

The server listens on port 8080 and keeps its SQLite database in the `/data` volume. Put it behind a reverse proxy that terminates TLS and set `GGL_BASE_URL` to the public URL (see `compose.example.yml`). Back up the master key together with the data volume: without the key, stored credentials cannot be decrypted.

The server refuses to start without a valid `GGL_MASTER_KEY`.

## Configuration

Environment variables (see `.env.example`): `GGL_MASTER_KEY` (required), `GGL_BASE_URL`, `GGL_DATA_DIR`, `GGL_LISTEN`, `GGL_LOG_FORMAT`, `GGL_TRUSTED_PROXIES` (set it behind a reverse proxy), `GGL_TRUST_CF_CONNECTING_IP`, `GGL_SETUP_TOKEN` (optionally gates the first-run admin setup), and an optional YAML file via `GGL_CONFIG`. Environment values win over the file.

## Development

Requires Go 1.27+, Node 24 and `make`.

```sh
make generate   # regenerate sqlc code (downloads a pinned sqlc into ./bin)
make test       # go test ./...
make lint       # go vet, golangci-lint (if installed), web lint and typecheck
make build      # build the web app, then a static binary at bin/ggl
export GGL_MASTER_KEY=$(openssl rand -base64 32)
make run        # backend on :8080 with data in ./data
make web-dev    # Vite dev server, proxies /api, /img and /healthz to :8080
```

See [AGENTS.md](AGENTS.md) and the [docs](docs/) for architecture and decisions.

## License

[AGPL-3.0-or-later](LICENSE).
