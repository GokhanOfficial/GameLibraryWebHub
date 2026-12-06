# Game Library Web Hub — Detailed Implementation Plan

## 1. Project Overview

Single-user web application that aggregates game libraries from multiple platforms (starting with Steam) into a unified, Heroic Games Launcher-style UI with large portrait cover art, fast FTS5-powered search, and an extensible connector architecture for future platform support.

---

## 2. Architecture Diagram

```mermaid
graph TB
    subgraph Frontend [Next.js App Router]
        UI[Pages: Dashboard, Library, Detail, Accounts]
        API_CLIENT[API Client Layer]
        UI --> API_CLIENT
    end

    subgraph Backend [FastAPI Async]
        ROUTER[API Routers]
        AUTH[Auth Middleware - Optional]
        SERVICES[Service Layer]
        CONNECTORS[Connector Registry]
        STEAM[Steam Connector]
        EPIC_STUB[Epic Stub]
        GOG_STUB[GOG Stub]
        AMAZON_STUB[Amazon Stub]
        SCHEDULER[APScheduler - Background Sync]
        MEDIA[Media Resolver]

        ROUTER --> AUTH
        AUTH --> SERVICES
        SERVICES --> CONNECTORS
        CONNECTORS --> STEAM
        CONNECTORS --> EPIC_STUB
        CONNECTORS --> GOG_STUB
        CONNECTORS --> AMAZON_STUB
        SERVICES --> MEDIA
        SCHEDULER --> SERVICES
    end

    subgraph Database [SQLite + FTS5]
        ACCOUNTS_TBL[accounts table]
        GAMES_TBL[games table]
        FTS[games_fts - FTS5 virtual table]
        TRIGGERS[Insert/Update/Delete Triggers]

        GAMES_TBL --> TRIGGERS
        TRIGGERS --> FTS
    end

    API_CLIENT -->|HTTP/JSON| ROUTER
    SERVICES --> ACCOUNTS_TBL
    SERVICES --> GAMES_TBL
    STEAM -->|Steam Web API| STEAM_API[Steam IPlayerService]
    MEDIA -->|HTTP HEAD/GET| STEAM_CDN[Steam CDN - Cover Images]
```

---

## 3. Repository File Tree

```
GameLibraryWebHub/
├── backend/
│   ├── alembic/
│   │   ├── env.py
│   │   ├── script.py.mako
│   │   └── versions/
│   │       └── 001_initial_schema.py
│   ├── alembic.ini
│   ├── app/
│   │   ├── __init__.py
│   │   ├── main.py                    # FastAPI app factory, lifespan, CORS
│   │   ├── config.py                  # Pydantic Settings (env vars)
│   │   ├── database.py                # SQLAlchemy async engine, session
│   │   ├── models/
│   │   │   ├── __init__.py
│   │   │   ├── account.py             # Account SQLAlchemy model
│   │   │   └── game.py                # Game SQLAlchemy model
│   │   ├── schemas/
│   │   │   ├── __init__.py
│   │   │   ├── account.py             # Pydantic v2 request/response schemas
│   │   │   ├── game.py                # Pydantic v2 request/response schemas
│   │   │   └── stats.py               # Stats response schema
│   │   ├── routers/
│   │   │   ├── __init__.py
│   │   │   ├── accounts.py            # /api/accounts endpoints
│   │   │   ├── games.py               # /api/games endpoints
│   │   │   └── stats.py               # /api/stats endpoint
│   │   ├── services/
│   │   │   ├── __init__.py
│   │   │   ├── account_service.py     # Account CRUD logic
│   │   │   ├── game_service.py        # Game query/upsert logic
│   │   │   ├── sync_service.py        # Orchestrates sync via connectors
│   │   │   └── stats_service.py       # Stats aggregation
│   │   ├── connectors/
│   │   │   ├── __init__.py
│   │   │   ├── base.py                # Abstract BaseConnector + registry
│   │   │   ├── steam.py               # Steam connector implementation
│   │   │   ├── epic_stub.py           # Epic Games stub
│   │   │   ├── gog_stub.py            # GOG stub
│   │   │   └── amazon_stub.py         # Amazon stub
│   │   ├── media/
│   │   │   ├── __init__.py
│   │   │   └── resolver.py            # Cover image URL resolver with fallback
│   │   ├── auth/
│   │   │   ├── __init__.py
│   │   │   └── middleware.py           # Optional simple auth (env password)
│   │   ├── fts/
│   │   │   ├── __init__.py
│   │   │   └── setup.py               # FTS5 table + trigger creation via raw SQL
│   │   └── scheduler/
│   │       ├── __init__.py
│   │       └── jobs.py                # APScheduler background sync jobs
│   ├── requirements.txt
│   ├── pyproject.toml
│   └── tests/
│       ├── __init__.py
│       ├── conftest.py
│       ├── test_accounts.py
│       ├── test_games.py
│       ├── test_sync.py
│       └── test_fts.py
├── frontend/
│   ├── package.json
│   ├── tsconfig.json
│   ├── tailwind.config.ts
│   ├── next.config.ts
│   ├── postcss.config.mjs
│   ├── components.json                # shadcn/ui config
│   ├── public/
│   │   └── placeholder-cover.png      # Fallback cover image
│   ├── src/
│   │   ├── app/
│   │   │   ├── layout.tsx             # Root layout with sidebar/nav
│   │   │   ├── page.tsx               # Dashboard page
│   │   │   ├── library/
│   │   │   │   └── page.tsx           # Library grid page
│   │   │   ├── games/
│   │   │   │   └── [id]/
│   │   │   │       └── page.tsx       # Game detail page
│   │   │   └── accounts/
│   │   │       └── page.tsx           # Accounts management page
│   │   ├── components/
│   │   │   ├── ui/                    # shadcn/ui components
│   │   │   ├── layout/
│   │   │   │   ├── sidebar.tsx        # App sidebar navigation
│   │   │   │   └── header.tsx         # Top header with search
│   │   │   ├── library/
│   │   │   │   ├── game-grid.tsx      # Responsive game card grid
│   │   │   │   ├── game-card.tsx      # Portrait cover card component
│   │   │   │   ├── search-bar.tsx     # FTS search input
│   │   │   │   ├── filter-bar.tsx     # Account/platform filter + sort
│   │   │   │   └── game-card-skeleton.tsx  # Loading skeleton
│   │   │   ├── games/
│   │   │   │   └── game-detail.tsx    # Game detail view component
│   │   │   ├── accounts/
│   │   │   │   ├── account-list.tsx   # Account list with toggles
│   │   │   │   ├── account-form.tsx   # Add/edit account form
│   │   │   │   └── sync-button.tsx    # Manual sync trigger
│   │   │   └── dashboard/
│   │   │       ├── stats-cards.tsx    # Stats overview cards
│   │   │       └── recent-games.tsx   # Recently played games
│   │   ├── lib/
│   │   │   ├── api.ts                 # API client (fetch wrapper)
│   │   │   ├── types.ts              # TypeScript interfaces
│   │   │   └── utils.ts              # Utility functions
│   │   └── hooks/
│   │       ├── use-games.ts           # Games data fetching hook
│   │       ├── use-accounts.ts        # Accounts data fetching hook
│   │       └── use-debounce.ts        # Debounce hook for search
│   └── tests/
│       └── ...
├── docker-compose.yml                 # Optional Docker setup
├── Dockerfile.backend
├── Dockerfile.frontend
├── .env.example
├── .gitignore
├── README.md
└── plans/
    ├── plan.md
    └── detailed-plan.md
```

---

## 4. Database Schema — Detailed

### 4.1 `accounts` Table

| Column | Type | Constraints | Notes |
|--------|------|-------------|-------|
| `id` | TEXT (UUID) | PK | UUID v4 as string |
| `platform` | TEXT | NOT NULL, CHECK IN list | `steam`, `epic`, `gog`, `amazon` |
| `display_name` | TEXT | NOT NULL | User-given friendly name |
| `external_id` | TEXT | NOT NULL | SteamID64 for Steam |
| `is_enabled` | BOOLEAN | NOT NULL DEFAULT 1 | Enable/disable sync |
| `last_sync_at` | DATETIME | NULLABLE | Last successful sync timestamp |
| `last_error` | TEXT | NULLABLE | Last sync error message |
| `created_at` | DATETIME | NOT NULL DEFAULT CURRENT_TIMESTAMP | |
| `updated_at` | DATETIME | NOT NULL DEFAULT CURRENT_TIMESTAMP | |

**Unique constraint:** `(platform, external_id)` — prevents duplicate Steam accounts with same SteamID64.

### 4.2 `games` Table

| Column | Type | Constraints | Notes |
|--------|------|-------------|-------|
| `id` | TEXT (UUID) | PK | UUID v4 as string |
| `account_id` | TEXT | FK → accounts.id, NOT NULL | Owning account |
| `platform` | TEXT | NOT NULL | Denormalized for query speed |
| `platform_app_id` | TEXT | NOT NULL | Steam appid as string |
| `title` | TEXT | NOT NULL | Game title |
| `playtime_minutes` | INTEGER | DEFAULT 0 | Total playtime |
| `last_played_at` | DATETIME | NULLABLE | Last played timestamp |
| `cover_portrait_url` | TEXT | NULLABLE | 600x900 portrait cover |
| `cover_landscape_url` | TEXT | NULLABLE | Header/capsule fallback |
| `store_url` | TEXT | NULLABLE | Link to store page |
| `raw_payload` | TEXT (JSON) | NULLABLE | Full API response for future use |
| `created_at` | DATETIME | NOT NULL DEFAULT CURRENT_TIMESTAMP | |
| `updated_at` | DATETIME | NOT NULL DEFAULT CURRENT_TIMESTAMP | |

**Unique constraint:** `(account_id, platform, platform_app_id)` — idempotent upsert key.

**Indexes:**
- `ix_games_account_platform` on `(account_id, platform)`
- `ix_games_platform_app` on `(platform_app_id, platform)` — for upsert lookups
- `ix_games_last_played` on `(last_played_at DESC NULLS LAST)`
- `ix_games_playtime` on `(playtime_minutes DESC)`
- `ix_games_title` on `(title)` — for alphabetical sort

### 4.3 FTS5 Virtual Table

```sql
-- External content FTS5 table
CREATE VIRTUAL TABLE IF NOT EXISTS games_fts USING fts5(
    title,
    account_display_name,
    platform,
    content=games_fts_content,
    content_rowid=rowid
);

-- Content table (shadow table for external content)
CREATE TABLE IF NOT EXISTS games_fts_content(
    rowid INTEGER PRIMARY KEY,
    game_id TEXT NOT NULL,
    title TEXT NOT NULL,
    account_display_name TEXT NOT NULL,
    platform TEXT NOT NULL
);

-- Triggers to keep FTS in sync
CREATE TRIGGER games_fts_ai AFTER INSERT ON games_fts_content BEGIN
    INSERT INTO games_fts(rowid, title, account_display_name, platform)
    VALUES (new.rowid, new.title, new.account_display_name, new.platform);
END;

CREATE TRIGGER games_fts_ad AFTER DELETE ON games_fts_content BEGIN
    INSERT INTO games_fts(games_fts, rowid, title, account_display_name, platform)
    VALUES('delete', old.rowid, old.title, old.account_display_name, old.platform);
END;

CREATE TRIGGER games_fts_au AFTER UPDATE ON games_fts_content BEGIN
    INSERT INTO games_fts(games_fts, rowid, title, account_display_name, platform)
    VALUES('delete', old.rowid, old.title, old.account_display_name, old.platform);
    INSERT INTO games_fts(rowid, title, account_display_name, platform)
    VALUES (new.rowid, new.title, new.account_display_name, new.platform);
END;
```

**FTS sync strategy:** After each game upsert/delete, the service layer inserts/updates/deletes corresponding rows in `games_fts_content`, which triggers FTS index updates automatically.

### 4.4 SQLite Pragmas

```python
# Applied on each connection
PRAGMA journal_mode = WAL;
PRAGMA busy_timeout = 5000;
PRAGMA synchronous = NORMAL;
PRAGMA foreign_keys = ON;
PRAGMA cache_size = -64000;  # 64MB cache
```

---

## 5. Connector Architecture — Detailed

### 5.1 Base Connector Interface

```python
# backend/app/connectors/base.py
from abc import ABC, abstractmethod
from typing import ClassVar

class BaseConnector(ABC):
    platform: ClassVar[str]  # e.g. 'steam', 'epic'
    display_name: ClassVar[str]  # e.g. 'Steam', 'Epic Games'

    @abstractmethod
    async def fetch_library(self, account: Account) -> list[RawGame]:
        """Fetch all games from the platform for the given account."""
        ...

    @abstractmethod
    def normalize(self, raw: RawGame, account: Account) -> GameCreate:
        """Convert platform-specific data to canonical game schema."""
        ...

    @abstractmethod
    def resolve_cover_urls(self, platform_app_id: str) -> CoverUrls:
        """Resolve portrait and landscape cover image URLs."""
        ...


class ConnectorRegistry:
    _connectors: dict[str, type[BaseConnector]] = {}

    @classmethod
    def register(cls, connector_class: type[BaseConnector]):
        cls._connectors[connector_class.platform] = connector_class
        return connector_class

    @classmethod
    def get(cls, platform: str) -> type[BaseConnector]:
        if platform not in cls._connectors:
            raise ValueError(f'No connector for platform: {platform}')
        return cls._connectors[platform]

    @classmethod
    def available_platforms(cls) -> list[str]:
        return list(cls._connectors.keys())
```

### 5.2 Steam Connector

```python
# backend/app/connectors/steam.py
@ConnectorRegistry.register
class SteamConnector(BaseConnector):
    platform = 'steam'
    display_name = 'Steam'

    OWNED_GAMES_URL = 'https://api.steampowered.com/IPlayerService/GetOwnedGames/v1/'
    PORTRAIT_URL = 'https://steamcdn-a.akamaihd.net/steam/apps/{appid}/library_600x900_2x.jpg'
    HEADER_URL = 'https://steamcdn-a.akamaihd.net/steam/apps/{appid}/header.jpg'
    STORE_URL = 'https://store.steampowered.com/app/{appid}'

    async def fetch_library(self, account: Account) -> list[dict]:
        # Call IPlayerService/GetOwnedGames with:
        #   key=STEAM_API_KEY
        #   steamid=account.external_id
        #   include_appinfo=1
        #   include_played_free_games=1
        ...

    def normalize(self, raw: dict, account: Account) -> GameCreate:
        # Map Steam response fields to canonical schema
        # appid -> platform_app_id
        # name -> title
        # playtime_forever -> playtime_minutes
        # rtime_last_played -> last_played_at (unix timestamp conversion)
        ...

    def resolve_cover_urls(self, appid: str) -> CoverUrls:
        # Return portrait + landscape URLs
        # Portrait: library_600x900_2x.jpg
        # Landscape: header.jpg (always available)
        ...
```

### 5.3 Stub Connectors

Each stub raises `NotImplementedError` with a helpful message. They are registered in the connector registry so the UI can show them as "coming soon" platforms.

```python
@ConnectorRegistry.register
class EpicStubConnector(BaseConnector):
    platform = 'epic'
    display_name = 'Epic Games'

    async def fetch_library(self, account):
        raise NotImplementedError('Epic Games connector coming soon')
    # ...
```

---

## 6. Sync Flow

```mermaid
sequenceDiagram
    participant UI as Frontend
    participant API as FastAPI
    participant SVC as SyncService
    participant CONN as SteamConnector
    participant STEAM as Steam Web API
    participant DB as SQLite

    UI->>API: POST /api/accounts/{id}/sync
    API->>SVC: trigger_sync(account_id)
    SVC->>DB: Get account by ID
    SVC->>CONN: fetch_library(account)
    CONN->>STEAM: GET IPlayerService/GetOwnedGames
    STEAM-->>CONN: Raw game list
    CONN-->>SVC: list of RawGame dicts

    loop For each raw game
        SVC->>CONN: normalize(raw, account)
        CONN->>CONN: resolve_cover_urls(appid)
        CONN-->>SVC: GameCreate schema
        SVC->>DB: UPSERT game (ON CONFLICT update)
        SVC->>DB: UPSERT games_fts_content row
    end

    SVC->>DB: Delete games no longer in library
    SVC->>DB: Update account.last_sync_at
    SVC-->>API: SyncResult with stats
    API-->>UI: 200 OK with sync summary
```

### Sync Details:
1. **Idempotent upsert:** Uses `(account_id, platform, platform_app_id)` as conflict key. On conflict, updates `title`, `playtime_minutes`, `last_played_at`, `cover_portrait_url`, `cover_landscape_url`, `raw_payload`, `updated_at`.
2. **Orphan cleanup:** Games that exist in DB but not in the fresh API response are deleted (user may have removed them from Steam).
3. **Error handling:** If sync fails, `last_error` is set on the account with the error message; `last_sync_at` is NOT updated.
4. **FTS sync:** After each game upsert, the corresponding `games_fts_content` row is also upserted (with the account's `display_name` denormalized).

---

## 7. Media Resolver — Cover Image Strategy

```mermaid
flowchart TD
    A[Game appid] --> B{Try portrait URL}
    B -->|library_600x900_2x.jpg| C[HTTP HEAD request]
    C -->|200 OK| D[Use portrait URL]
    C -->|404/error| E{Try library_600x900.jpg}
    E -->|HTTP HEAD| F{200?}
    F -->|Yes| G[Use this as portrait]
    F -->|No| H[Set portrait = null]
    A --> I[Always set landscape URL]
    I --> J[header.jpg - always available]
```

**URL patterns for Steam:**
- Portrait (preferred): `https://steamcdn-a.akamaihd.net/steam/apps/{appid}/library_600x900_2x.jpg`
- Portrait (fallback): `https://steamcdn-a.akamaihd.net/steam/apps/{appid}/library_600x900.jpg`
- Landscape (always): `https://steamcdn-a.akamaihd.net/steam/apps/{appid}/header.jpg`

**Optimization:** During sync, batch HEAD requests with `asyncio.gather` with concurrency limit (semaphore, max 10 concurrent) to avoid hammering Steam CDN.

---

## 8. API Endpoints — Detailed

### 8.1 Accounts

| Method | Path | Body/Params | Response | Notes |
|--------|------|-------------|----------|-------|
| `GET` | `/api/accounts` | — | `AccountListResponse` | All accounts |
| `POST` | `/api/accounts` | `{platform, external_id, display_name}` | `AccountResponse` | Create account |
| `PATCH` | `/api/accounts/{id}` | `{display_name?, is_enabled?}` | `AccountResponse` | Update account |
| `DELETE` | `/api/accounts/{id}` | — | `204` | Delete account + its games |
| `POST` | `/api/accounts/{id}/sync` | — | `SyncResultResponse` | Trigger manual sync |

### 8.2 Games

| Method | Path | Params | Response | Notes |
|--------|------|--------|----------|-------|
| `GET` | `/api/games` | `q?, account_id?, platform?, sort?, order?, limit?, offset?` | `GameListResponse` | Paginated, FTS search |
| `GET` | `/api/games/{id}` | — | `GameDetailResponse` | Single game detail |

**Sort options:** `title`, `playtime`, `last_played`, `recently_added`
**Order:** `asc`, `desc` (default: depends on sort field)

### 8.3 Stats

| Method | Path | Response | Notes |
|--------|------|----------|-------|
| `GET` | `/api/stats` | `StatsResponse` | Aggregate stats |

**StatsResponse fields:**
- `total_games`: int
- `total_accounts`: int
- `total_playtime_hours`: float
- `games_by_platform`: dict mapping platform to count
- `games_by_account`: list of account name to count pairs
- `last_sync_at`: datetime or null
- `recently_played`: list of 5 most recently played games

### 8.4 Auth (Optional)

| Method | Path | Body | Response | Notes |
|--------|------|------|----------|-------|
| `POST` | `/api/auth/login` | `{password}` | `{token}` | Returns JWT |
| `GET` | `/api/auth/me` | — | `{authenticated: bool}` | Check auth status |

If `ADMIN_PASSWORD` env var is not set, auth is disabled and all endpoints are open.

---

## 9. Frontend Pages — Detailed

### 9.1 Dashboard (`/`)

- **Stats cards:** Total games, total accounts, total playtime hours, last sync time
- **Recently played:** Horizontal scroll of last 10 played games (small portrait cards)
- **Account status:** Quick view of each account's sync status
- **Quick actions:** "Sync All" button

### 9.2 Library (`/library`)

- **Search bar:** Debounced input (300ms), calls `/api/games?q=...` using FTS5
- **Filter bar:** Dropdown for account filter, platform filter (future), sort selector
- **Game grid:** CSS Grid responsive layout
  - Mobile: 2 columns
  - Tablet: 3-4 columns
  - Desktop: 5-6 columns
  - Card aspect ratio: 2:3 (portrait, matching Steam library assets)
- **Game card:**
  - Portrait cover image with lazy loading
  - Title overlay at bottom (gradient fade)
  - Platform badge (small icon, top-left)
  - Account badge (display name, top-right)
  - Hover: slight scale up + glow effect
  - Fallback: landscape image with letterboxing, or placeholder
- **Infinite scroll or pagination:** Load 50 games at a time, load more on scroll
- **Skeleton loading:** Show card-shaped skeletons while loading

### 9.3 Game Detail (`/games/[id]`)

- **Hero section:** Large portrait cover (left) + info panel (right)
- **Info panel:**
  - Title (large)
  - Platform + account badge
  - Playtime (formatted: "123.5 hours")
  - Last played (relative: "3 days ago")
  - Store link (external, opens in new tab)
- **Raw data section:** Collapsible JSON viewer for `raw_payload` (dev/debug)

### 9.4 Accounts (`/accounts`)

- **Add account form:**
  - Platform selector (dropdown, only Steam enabled for now)
  - External ID input (SteamID64)
  - Display name input
  - Submit button
- **Account list:**
  - Card per account showing:
    - Display name + platform icon
    - External ID
    - Enable/disable toggle (shadcn Switch)
    - Last sync time (relative)
    - Last error (if any, red alert)
    - "Sync Now" button with loading spinner
    - "Delete" button with confirmation dialog

---

## 10. Authentication Flow

```mermaid
flowchart TD
    A[Request arrives] --> B{ADMIN_PASSWORD env set?}
    B -->|No| C[Skip auth - all requests allowed]
    B -->|Yes| D{Authorization header present?}
    D -->|No| E[Return 401 Unauthorized]
    D -->|Yes| F{Validate JWT token}
    F -->|Valid| G[Allow request]
    F -->|Invalid/Expired| E
```

- JWT with HS256, secret derived from `ADMIN_PASSWORD`
- Token expiry: 24 hours
- Frontend stores token in httpOnly cookie or localStorage
- Login page shown only when `ADMIN_PASSWORD` is configured

---

## 11. Configuration / Environment Variables

```env
# .env.example

# Required
STEAM_API_KEY=your_steam_api_key_here

# Database
DATABASE_URL=sqlite+aiosqlite:///./data/gamelibrary.db

# Optional Auth
ADMIN_PASSWORD=                    # Leave empty to disable auth

# Backend
BACKEND_HOST=0.0.0.0
BACKEND_PORT=8000
CORS_ORIGINS=http://localhost:3000

# Scheduler
SYNC_INTERVAL_HOURS=6             # Auto-sync interval (0 to disable)

# Frontend
NEXT_PUBLIC_API_URL=http://localhost:8000
```

---

## 12. Docker Setup (Optional)

```yaml
# docker-compose.yml
services:
  backend:
    build:
      context: ./backend
      dockerfile: ../Dockerfile.backend
    ports:
      - '8000:8000'
    volumes:
      - db_data:/app/data
    env_file:
      - .env

  frontend:
    build:
      context: ./frontend
      dockerfile: ../Dockerfile.frontend
    ports:
      - '3000:3000'
    environment:
      - NEXT_PUBLIC_API_URL=http://backend:8000
    depends_on:
      - backend

volumes:
  db_data:
```

---

## 13. Implementation Milestones

### M1: Backend Foundation
- Project scaffolding (pyproject.toml, requirements, folder structure)
- SQLAlchemy models for `accounts` and `games`
- Database setup with async SQLite (aiosqlite)
- Alembic configuration and initial migration
- SQLite pragmas (WAL mode, etc.)
- Pydantic v2 schemas for all request/response types
- Config module with Pydantic Settings

### M2: Connector Architecture + Steam
- Base connector abstract class + connector registry
- Steam connector: `fetch_library` via IPlayerService/GetOwnedGames
- Steam connector: `normalize` mapping
- Media resolver: portrait/landscape URL resolution with HEAD check
- Stub connectors for Epic/GOG/Amazon (registered but raise NotImplementedError)

### M3: API Endpoints
- Account CRUD endpoints (GET/POST/PATCH/DELETE)
- Manual sync endpoint (POST /api/accounts/{id}/sync)
- Games list endpoint with pagination, filtering, sorting
- Game detail endpoint
- Stats endpoint
- CORS middleware configuration
- Optional auth middleware (JWT)

### M4: FTS5 Search
- FTS5 virtual table creation (raw SQL in migration or setup)
- games_fts_content shadow table
- Insert/Update/Delete triggers
- FTS MATCH query integration in games list endpoint
- Search ranking (bm25)

### M5: Background Scheduler
- APScheduler setup in FastAPI lifespan
- Periodic sync job (configurable interval)
- Sync all enabled accounts
- Error handling and logging

### M6: Frontend Foundation
- Next.js project scaffolding with App Router
- Tailwind CSS + shadcn/ui setup
- Root layout with sidebar navigation
- API client library (typed fetch wrapper)
- TypeScript interfaces matching backend schemas

### M7: Frontend — Library Page
- Game grid component with responsive CSS Grid
- Game card component (portrait cover, title overlay, badges)
- Search bar with debounced FTS query
- Filter bar (account, sort)
- Skeleton loading states
- Infinite scroll or load-more pagination
- Image lazy loading with fallback

### M8: Frontend — Game Detail Page
- Hero layout with portrait cover + info panel
- Playtime and last-played formatting
- Store link
- Raw payload viewer (collapsible)

### M9: Frontend — Accounts Page
- Add account form with validation
- Account list with enable/disable toggles
- Sync Now button with loading state
- Error display
- Delete with confirmation

### M10: Frontend — Dashboard
- Stats cards
- Recently played games section
- Account sync status overview

### M11: Polish and Documentation
- README with setup instructions, Steam API key guide, run commands
- .env.example
- Docker files
- Error handling improvements
- Dark theme as default
- Final testing and bug fixes

---

## 14. Key Technical Decisions

| Decision | Choice | Rationale |
|----------|--------|-----------|
| DB IDs | UUID v4 as TEXT | Avoids integer ID guessing, works well with SQLite |
| Async SQLite | aiosqlite | Required for FastAPI async; single-user so no concurrency issues |
| FTS approach | External content FTS5 | Keeps FTS index separate, trigger-based sync is reliable |
| Cover resolution | Sync-time HEAD check | Avoids runtime latency; URLs cached in DB |
| Scheduler | APScheduler | No Redis dependency; runs in-process |
| Frontend data fetching | SWR or React Query pattern via custom hooks | Caching, revalidation, optimistic updates |
| Auth | Optional JWT | Single-user app; auth is nice-to-have, not critical |
| Connector pattern | Registry + ABC | New platforms only need a new file + registration |

---

## 15. Risk Mitigation

| Risk | Mitigation |
|------|------------|
| Steam profile is private | Show clear error message on sync; guide user to make game list public |
| Portrait cover 404 for some games | Fallback chain: 600x900_2x → 600x900 → header.jpg → placeholder |
| Large libraries slow to sync | Batch upserts; async HTTP with semaphore; progress reporting |
| SQLite write contention | WAL mode + busy_timeout; single-user so minimal risk |
| FTS index out of sync | Trigger-based approach; rebuild command as safety net |
