# GOG V1 Integration Plan

## Scope
- Include only:
  - GOG OAuth login flow
  - Access token refresh flow
  - Owned games sync into existing library model
- Exclude for now:
  - Wishlist
  - Social/friends
  - Profile/settings mutation endpoints

## Current Codebase Anchors
- Connector abstraction: `BaseConnector` and registry in `backend/app/connectors/base.py`
- Current GOG placeholder: `backend/app/connectors/gog_stub.py`
- Sync orchestration: `backend/app/services/sync_service.py`
- Credential encryption service: `backend/app/services/credentials_service.py`
- Account APIs: `backend/app/routers/accounts.py`
- Epic pattern reference: `backend/app/connectors/epic.py`

## Target Design

### 1) Data model and token lifecycle
- Reuse `account_credentials` encrypted blob pattern for GOG.
- Store JSON blob under platform `gog` with fields:
  - `access_token`
  - `refresh_token`
  - `token_type` default `bearer`
  - `expires_in`
  - `expires_at` UTC ISO timestamp
  - `scope`
  - `session_id`
  - `user_id`
  - `obtained_at`
- Refresh strategy:
  - During sync, check expiry with small safety window such as 120 seconds.
  - If expired or near expiry, call GOG token endpoint with `grant_type=refresh_token`.
  - Persist refreshed blob before library calls.
  - On refresh failure, set account sync error and mark account disconnected for API response state.

### 2) Backend API contract
- Add GOG auth routes analogous to Epic connect flow but browser-based OAuth:
  - `GET /api/gog/auth-url?account_id=<id>`
    - Returns prebuilt URL for `https://auth.gog.com/auth` with required query params.
  - `POST /api/gog/exchange-code`
    - Input: `account_id`, `code`
    - Exchanges code for token using GOG `/token` with `authorization_code` grant.
    - Stores encrypted token blob.
    - Optionally calls `userData.json` to set/verify `external_id` and improve display metadata.
  - `GET /api/gog/status/{account_id}`
    - Returns `is_connected`, token expiry timestamp, and lightweight diagnostic state.
  - `DELETE /api/gog/disconnect/{account_id}`
    - Deletes stored credentials for platform `gog`.
- Keep account create behavior unchanged: GOG account can be created before connect, like Epic.

### 3) GOG connector implementation
- Replace `backend/app/connectors/gog_stub.py` implementation with real connector class:
  - `fetch_library(account)`:
    - Load and decrypt GOG credentials.
    - Ensure valid access token, refresh if needed.
    - `GET https://embed.gog.com/user/data/games` with `Authorization: Bearer <token>`.
    - For each owned id, fetch detail via `GET /account/gameDetails/{id}.json`.
    - Handle partial failures gracefully, continue when individual detail calls fail.
  - `normalize(raw, account)`:
    - `platform_app_id` = GOG numeric product id as string.
    - `title` from details.
    - `playtime_minutes` = 0 default for v1.
    - `last_played_at` = null for v1.
    - `store_url` set to GOG product/forum link if reliable in payload; else null.
    - `raw_payload` as JSON string.
  - `resolve_cover_urls(platform_app_id)`:
    - Use data captured from detail response cache map.
    - Convert protocol-relative image URLs `//...` to `https://...`.
    - Provide portrait candidate plus landscape fallback where available.

### 4) Sync service adjustments
- Extend branch in sync flow for `gog` cover resolution similar to epic path:
  - Build batch items from normalized URL candidates.
  - Validate with existing media resolver.
  - Persist resolved portrait/landscape links.
- Error handling:
  - Distinguish credential missing vs refresh failure vs library fetch failure in connector errors.
  - Preserve existing behavior of writing `last_error` and returning structured `SyncResultResponse`.

### 5) Frontend UX flow
- Accounts page updates for GOG rows:
  - If not connected: show `Connect GOG` button.
  - `Connect GOG` opens returned auth URL in popup/new tab.
  - After redirect captures `code`, frontend posts `exchange-code` to backend.
  - Refresh account list and show connected state.
- Show `Reconnect` or `Disconnect` controls when token invalid or user wants unlink.
- Sync button behavior remains same once connected.

### 6) Security and operational constraints
- Never store plaintext tokens in DB.
- Never expose access/refresh tokens in API responses or logs.
- Keep GOG client secret server-side only.
- Add redaction in error logs for any accidental token-like substrings.
- Use request timeouts and retry policy for GOG calls with bounded attempts.

### 7) Validation and tests
- Unit tests:
  - Token expiry check and refresh decision logic.
  - Token refresh response mapping into stored blob.
  - Normalize mapping from sample game detail payload.
- Integration tests:
  - Mock GOG endpoints for auth code exchange and refresh.
  - Mock owned games list and detail fan-out.
  - Verify DB upsert and orphan cleanup through sync service.
- Manual QA:
  - Create gog account -> connect -> sync -> verify games in library UI.
  - Force token expiry -> sync -> verify automatic refresh path.
  - Revoke/invalid refresh token -> sync -> verify meaningful error surfaced.

## Implementation Handoff Checklist for Code Mode
- Add GOG config constants and env variables in backend config.
- Add GOG auth router and request/response schemas.
- Add/extend account service logic for `is_connected` on GOG.
- Implement token helper service for exchange/refresh operations.
- Implement real GOG connector in `backend/app/connectors/gog_stub.py` or rename to `gog.py` and register.
- Update connector imports in `backend/app/connectors/__init__.py`.
- Extend sync-service cover branch for `gog`.
- Add frontend API client methods for GOG auth/status/disconnect.
- Add accounts UI controls for GOG connect lifecycle.
- Add tests and update docs in README.

## Sequence Diagram
```mermaid
sequenceDiagram
    participant U as User
    participant FE as Frontend
    participant BE as Backend
    participant GA as auth.gog.com
    participant GE as embed.gog.com

    U->>FE: Click Connect GOG
    FE->>BE: Request GOG auth URL
    BE-->>FE: Auth URL
    FE->>GA: Open login page
    GA-->>FE: Redirect with code
    FE->>BE: Exchange code
    BE->>GA: Token request authorization_code
    GA-->>BE: access_token refresh_token expires_in
    BE-->>FE: Connected

    U->>FE: Click Sync
    FE->>BE: POST sync account
    BE->>BE: Ensure token valid refresh if near expiry
    BE->>GE: GET user data games
    loop each owned game id
        BE->>GE: GET account gameDetails id
        GE-->>BE: game detail payload
    end
    BE-->>FE: Sync result
```
