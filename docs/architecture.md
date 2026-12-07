# Architecture

GeekGameLibrary is one Go binary that serves a JSON API, an embedded React single-page app, and a signed image proxy, backed by one SQLite file. Decisions behind this design are in [decisions.md](decisions.md).

```
browser ──► /api/v1/*   JSON API (session cookie + CSRF)
        ──► /img/*      signed image proxy (no session, cacheable)
        ──► /*          embedded SPA (index.html fallback)

Go binary ─┬─ httpapi ── auth, users, invites, groups, library, accounts, admin
           ├─ sync ───── scheduler ─► stores/{steam,epic,gog,amazon}
           ├─ matching ─ IGDB client + title normalizer
           ├─ imgproxy
           └─ db (SQLite, WAL) ── /data/ggl.db
```

## Repository layout

```
cmd/ggl/                 main package: flags, config load, wiring, graceful shutdown
internal/
  config/                config file + env loading, validation, lock tracking for the admin panel
  crypto/                AES-256-GCM sealing, HKDF subkeys (token encryption, image signing, CSRF)
  db/
    migrations/          goose SQL migrations (embedded)
    queries/             sqlc query files
    sqlc/                generated code (do not edit)
  auth/                  argon2id, sessions, CSRF, login rate limiting
  users/ groups/ invites/
  library/               unified, personal and group library queries and filters
  stores/                connector interface, shared types, registry
    steam/ epic/ gog/ amazon/
  sync/                  scheduler, per-account runner, sync-safety rules
  matching/              IGDB client, normalization, match/merge/split
  imgproxy/              URL signing, allowlist, streaming fetch
  httpapi/               router, middleware, handlers, error mapping
  httpjson/              shared JSON response/decoding helpers and the error shape
web/                     Vite + React app; `web/embed.go` embeds `web/dist`
docs/                    decisions, architecture, roadmap, legacy notes
.github/workflows/       CI, image publish, upstream watch
```

Generated code (`internal/db/sqlc`) is committed. Tools (`sqlc`, `goose`) are pinned with Go `tool` directives in `go.mod`.

## Data model

All ids are integers unless noted. Timestamps are UTC Unix seconds.

| Table | Purpose | Key columns |
|---|---|---|
| `users` | Accounts | `username` (unique, case-insensitive), `display_name`, `password_hash`, `role` (`admin`/`user`), `locale`, `theme`, `default_group_id`, `disabled_at` |
| `sessions` | Login sessions | `token_hash` (SHA-256 of cookie value), `user_id`, `expires_at`, `last_seen_at`, `user_agent` |
| `invites` | Instance and group invites | `token_hash`, `kind` (`instance`/`group`), `group_id`, `created_by`, `expires_at`, `max_uses`, `use_count` |
| `groups` | Sharing groups | `name`, `created_by` |
| `group_members` | Membership | PK (`group_id`, `user_id`), `role` (`owner`/`member`), `joined_at` |
| `store_accounts` | Linked store accounts | `user_id`, `store`, `external_id`, `display_name`, `status` (`ok`/`warning`/`needs_reauth`/`error`), `last_sync_at`, `last_error`, `next_sync_at`, `item_count`; unique (`store`, `external_id`) |
| `store_credentials` | Encrypted secrets per account | PK `account_id`, `ciphertext`, `key_version`, `expires_at` |
| `pending_auth` | In-flight link flows (PKCE verifier, device serial, OpenID nonce) | `user_id`, `store`, `ciphertext`, `expires_at` |
| `games` | Canonical games | `title`, `sort_title`, `normalized_title`, `igdb_id` (unique, nullable), `summary`, `genres` (JSON), `release_date`, artwork URLs |
| `store_products` | A product in one store's catalog | unique (`store`, `store_product_id`), `title`, `game_id`, `match_source` (`igdb`/`title`/`manual`), `match_locked`, store artwork URLs, `launch_ref`, `store_url`, `raw` (JSON) |
| `ownerships` | Account owns product | PK (`account_id`, `product_id`), `playtime_minutes`, `last_played_at`, `first_seen_at`, `missing_since` |
| `hidden_games` | User hides a game from group views | PK (`user_id`, `game_id`) |
| `settings` | Admin-panel runtime settings | `key`, `value` (JSON) |
| `games_fts` | FTS5 index over `games.title` | maintained by triggers |

Visibility rule: a game is visible in group G to a member when at least one member of G owns it through a non-missing ownership and that owner has not hidden it. A user's own library ignores `hidden_games`.

## Store connectors

Each store implements one interface in `internal/stores`:

```go
type Connector interface {
    Store() Store
    // Starts a link flow. Returns either a redirect URL (Steam OpenID) or
    // paste instructions plus a sign-in URL (Epic, GOG, Amazon). Any state
    // that must survive until completion goes into pending_auth.
    BeginLink(ctx context.Context, req BeginLinkRequest) (LinkStart, error)
    // Finishes the flow from the callback or pasted value and returns the
    // account identity plus credentials to encrypt and store.
    CompleteLink(ctx context.Context, req CompleteLinkRequest) (LinkedAccount, error)
    // Lists owned products. May return refreshed credentials, which the
    // caller persists before using the result.
    FetchLibrary(ctx context.Context, acct AccountRef, creds Credentials) (LibraryResult, error)
}
```

Errors are classified so sync can react: `ErrNeedsReauth`, `ErrRateLimited`, `ErrPrivateProfile`, transient network errors and permanent errors.

Ported code (Epic from legendary, GOG from heroic-gogdl, Amazon from nile) carries a header comment naming the upstream repository, file and commit. Those references feed the upstream-watch workflow.

## Sync

- The scheduler wakes every minute and runs accounts whose `next_sync_at` has passed. Concurrency is bounded globally and limited to one run per account.
- A run fetches the library, persists refreshed credentials first, then upserts `store_products` and `ownerships` in one transaction.
- Sync safety (D13): a failed or empty fetch for an account that had items changes nothing except status. Rows absent from a successful non-empty fetch get `missing_since`; they are hidden from views and purged after 30 days.
- After a sync, newly seen products are queued for matching. Matching never blocks a sync.

## Matching

1. Look up IGDB `external_games` by store id; on a hit, attach or create the canonical game by `igdb_id`.
2. Otherwise, match by normalized title (case, punctuation, edition suffixes, trademark symbols, roman numerals).
3. Otherwise, create a canonical game from the store product.
Products with `match_locked` are never re-matched. Admin merge and split set the lock.

IGDB is rate-limited to 4 requests per second; lookups are batched.

## HTTP API

- JSON under `/api/v1`. Errors use one shape: `{"error": {"code": "...", "message": "..."}}`. Internal error text never reaches clients.
- Session cookie `ggl_session` (HttpOnly, SameSite=Lax, Path=/, Secure when `GGL_BASE_URL` is https) holds 32 random bytes; the `sessions` row stores only their SHA-256. Sessions last 30 days, sliding; `last_seen_at`/`expires_at` are written at most once per 10 minutes. Lookups reject expired sessions and disabled users and read the role on every request. Password change revokes the user's other sessions.
- CSRF: the token is `base64url(HMAC-SHA256(csrfKey, session token hash))`, so it is stateless and bound to one session. It is sent in the non-HttpOnly `ggl_csrf` cookie and in `/auth/me`; with a session, unsafe methods must echo it in `X-CSRF-Token` (constant-time compare). In addition, every unsafe API request from a cross-origin browser context is rejected using `Sec-Fetch-Site` / `Origin` (Go's `http.CrossOriginProtection`, with the `GGL_BASE_URL` origin trusted); this is the only CSRF defense for anonymous endpoints (login, setup). JSON bodies require `Content-Type: application/json`, are capped at 64 KiB and reject unknown fields.
- Passwords: argon2id, PHC string, m=19 MiB, t=2, p=1 (OWASP baseline; about 40 ms on one arm64 core), at most 2 hashes at once. Unknown usernames are verified against a dummy hash to equalize timing; hashes are upgraded on login when parameters change. Passwords are 10 characters to 256 bytes; usernames 3 to 32 of `[A-Za-z0-9_.-]`.
- Login rate limiting is in memory, per client IP (IPv6 by /64; 20 free failures) and per username (5 free failures). Each further failure locks the key for 30 s doubling up to 15 min; responses are 429 with `Retry-After`. Forwarding headers (`CF-Connecting-IP`, `X-Forwarded-For`) are honored only from `GGL_TRUSTED_PROXIES`.
- An hourly janitor deletes expired `sessions` and `pending_auth` rows.
- The SPA is served from the embedded `web/dist`, with an `index.html` fallback for client routes.
- `/healthz` returns liveness; the binary has a `healthcheck` subcommand for container health checks without curl.

## Image proxy

`/img/<sig>/<payload>.<ext>`. The payload is the base64url source URL; the signature is HMAC-SHA256 with a key derived from the master key. The handler checks the signature and the host allowlist, streams the response with a size cap and timeout, never writes to disk, and sets long-lived public cache headers.

## Configuration

Order of precedence: environment > config file > admin-panel setting > default. Values from the environment or file are reported as locked to the admin panel. Environment variables use the `GGL_` prefix.

| Setting | Env | Notes |
|---|---|---|
| Master key | `GGL_MASTER_KEY` | Required. 32 random bytes, base64. Startup fails without a valid key. |
| Public base URL | `GGL_BASE_URL` | Needed for Steam OpenID return URLs and cookies. |
| Data dir | `GGL_DATA_DIR` | Default `/data`. |
| Trusted proxies | `GGL_TRUSTED_PROXIES` | Comma-separated IPs/CIDRs of reverse proxies whose `X-Forwarded-For` / `CF-Connecting-IP` are trusted for the client IP. Default: none. List only proxies that overwrite these headers. |
| Steam Web API key | `GGL_STEAM_API_KEY` | Instance-wide key. |
| IGDB credentials | `GGL_IGDB_CLIENT_ID`, `GGL_IGDB_CLIENT_SECRET` | Twitch application. |
| Sync interval | `GGL_SYNC_INTERVAL`, file key `sync_interval` | Default `12h`, between 15m and 720h. The admin-panel setting `sync.interval` (same range) applies only when neither the environment nor the file sets it; `internal/settings` is the single runtime source and the sync engine reads the value at every scheduling decision. |

## Frontend

React, Vite, TypeScript, Tailwind CSS, shadcn/ui. TanStack Router for type-safe routes and TanStack Query for server state. i18next for EN and TR. Light and dark themes come from CSS variables and follow the system theme unless the user picks one. The app is built in CI and embedded into the binary.

UI notes: Vitrin tokens live in `web/src/index.css` (light, and `.dark` on `<html>`); component CSS ported from the prototype is in `web/src/styles/`. Library filter state lives in URL search params (`web/src/lib/search.ts`). The cover wall is virtualized (`@tanstack/react-virtual`), with the detail panel as a virtual row below the selected tile. `npm run dev:mock` (vite mode `mock`) replaces `fetch` with an in-browser fake API from `web/src/api/mock/`; the import is compiled out of every other build. Mock flags via `?mock=`: `large` (3000 games), `anon`, `setup`, `empty`.

## Deployment

A multi-stage Dockerfile: Node builds `web/dist`, Go builds a static binary, and the final image is distroless and non-root with `/data` as a volume. CI publishes `linux/amd64` and `linux/arm64` images to GHCR. A `compose.example.yml` shows a minimal deployment behind a reverse proxy.
