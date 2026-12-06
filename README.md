# Game Library Hub

A single-user web application that aggregates your game libraries from multiple platforms (starting with Steam) into a unified, Heroic Games Launcher-style UI with large portrait cover art and fast full-text search.

![Game Library Hub](https://via.placeholder.com/1200x600/1a1a2e/4a9eff?text=Game+Library+Hub)

## Features

- 🎮 **Multi-account Steam support** — Add multiple Steam accounts, each with a custom display name
- 🖼️ **Heroic-style UI** — Large portrait cover art in a responsive grid (2–6 columns)
- 🔍 **Fast FTS5 search** — SQLite FTS5 full-text search across titles
- 🔄 **Auto-sync** — Configurable background sync (default: every 6 hours)
- 📊 **Stats dashboard** — Total games, playtime, recently played
- 🔌 **Extensible connector architecture** — Steam/Epic/GOG/Amazon connectors
- 🌙 **Dark theme** — Default dark UI

## Tech Stack

| Layer | Technology |
|-------|-----------|
| Backend | Python 3.12, FastAPI (async), SQLAlchemy 2.x, Alembic |
| Database | SQLite + FTS5 (via aiosqlite) |
| Frontend | Next.js 15 (App Router), TypeScript, Tailwind CSS, shadcn/ui |
| HTTP Client | httpx (async) |
| Scheduler | APScheduler |
| Auth | Optional JWT (python-jose) |

---

## Prerequisites

- Python 3.12+
- Node.js 22+
- A Steam Web API key (free)
- Your SteamID64
- `nile` CLI installed and available in PATH (for Amazon Games integration)

---

## Getting Your Steam API Key

1. Go to [https://steamcommunity.com/dev/apikey](https://steamcommunity.com/dev/apikey)
2. Log in with your Steam account
3. Enter a domain name (e.g., `localhost`) and click **Register**
4. Copy the API key

## Finding Your SteamID64

1. Go to [https://steamid.io](https://steamid.io)
2. Enter your Steam profile URL or username
3. Copy the **steamID64** value (a 17-digit number like `76561198000000000`)

> **Important:** Your Steam game library must be set to **Public** for the sync to work.
> Go to Steam → Profile → Edit Profile → Privacy Settings → Game Details → **Public**

---

## Quick Start (Local Development)

### 1. Clone and configure

```bash
git clone <repo-url>
cd GameLibraryWebHub
cp .env.example .env
```

Edit `.env` and set your `STEAM_API_KEY`.

### 2. Backend setup

```bash
cd backend

# Create virtual environment
python -m venv .venv
source .venv/bin/activate  # Windows: .venv\Scripts\activate

# Install dependencies
pip install -r requirements.txt

# Run database migrations
alembic upgrade head

# Start the backend server
uvicorn app.main:app --reload --host 0.0.0.0 --port 8000
```

The API will be available at `http://localhost:8000`
- API docs: `http://localhost:8000/api/docs`
- Health check: `http://localhost:8000/api/health`

### 3. Frontend setup

```bash
cd frontend

# Install dependencies
npm install

# Start the development server
npm run dev
```

The UI will be available at `http://localhost:3000`

---

## Docker (Optional)

```bash
# Copy and configure environment
cp .env.example .env
# Edit .env with your STEAM_API_KEY

# Build and start both services
docker compose up --build

# Run in background
docker compose up -d --build
```

- Frontend: `http://localhost:3000`
- Backend API: `http://localhost:8000`
- SQLite data is persisted in a Docker volume (`db_data`)

---

## Usage

### Adding a Steam Account

1. Navigate to **Accounts** in the sidebar
2. Click **Add Account**
3. Enter your **Display Name** (e.g., "My Main Account")
4. Enter your **SteamID64** (17-digit number)
5. Click **Add Account**
6. Click **Sync Now** to fetch your game library

### Syncing

- **Manual sync:** Click "Sync Now" on any account in the Accounts page
- **Auto-sync:** Configured via `SYNC_INTERVAL_HOURS` in `.env` (default: 6 hours, 0 = disabled)
- **Sync all:** Click "Sync All" on the Dashboard

### Searching

Use the search bar in the Library page to search by game title using FTS5 full-text search. The search supports:
- Prefix matching: `witc` matches "The Witcher"
- Phrase search: `"dark souls"` matches exact phrase

---

## Sync Flow

```
POST /api/accounts/{id}/sync
  ↓
SyncService.sync_account(account)
  ↓
ConnectorRegistry.get_instance("steam")
  ↓
SteamConnector.fetch_library(account)
  → GET IPlayerService/GetOwnedGames (Steam Web API)
  ↓
For each game:
  SteamConnector.normalize(raw, account)
  ↓
MediaResolver.resolve_covers_batch(appids)
  → HTTP HEAD requests to Steam CDN (max 10 concurrent)
  → portrait_2x → portrait → landscape fallback
  ↓
GameService.upsert_game(...)
  → INSERT OR UPDATE games table
  → UPSERT games_fts_content (triggers update FTS index)
  ↓
Delete orphaned games (no longer in library)
  ↓
AccountService.set_sync_success(account_id)
```

---

## API Reference

### Accounts

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/api/accounts` | List all accounts |
| `POST` | `/api/accounts` | Add a new account |
| `PATCH` | `/api/accounts/{id}` | Update display_name / is_enabled |
| `DELETE` | `/api/accounts/{id}` | Delete account + games |
| `POST` | `/api/accounts/{id}/sync` | Trigger manual sync |

### Games

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/api/games` | List games (with `q`, `account_id`, `sort`, `order`, `limit`, `offset`) |
| `GET` | `/api/games/{id}` | Get game details |

### Stats & Misc

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/api/stats` | Aggregate statistics |
| `GET` | `/api/platforms` | List registered platform connectors |
| `GET` | `/api/health` | Health check |
| `POST` | `/api/auth/login` | Login (if `ADMIN_PASSWORD` is set) |

---

## Adding a New Platform Connector

1. Create `backend/app/connectors/myplatform.py`:

```python
from app.connectors.base import BaseConnector, ConnectorRegistry, CoverUrls, GameCreate

@ConnectorRegistry.register
class MyPlatformConnector(BaseConnector):
    platform = "myplatform"
    display_name = "My Platform"
    is_implemented = True

    async def fetch_library(self, account):
        # Call platform API, return list of raw dicts
        ...

    def normalize(self, raw, account):
        # Map raw data to GameCreate
        return GameCreate(...)

    def resolve_cover_urls(self, platform_app_id):
        return CoverUrls(portrait_url=..., landscape_url=...)
```

2. Import it in `backend/app/connectors/__init__.py`:

```python
from app.connectors import myplatform  # noqa: F401
```

3. Add `"myplatform"` to the `SUPPORTED_PLATFORMS` literal in `backend/app/schemas/account.py`.

That's it — the UI, DB, and sync service work automatically.

---

## Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `STEAM_API_KEY` | *(required)* | Steam Web API key |
| `DATABASE_URL` | `sqlite+aiosqlite:///./data/gamelibrary.db` | SQLite database path |
| `CREDENTIALS_ENCRYPTION_KEY` | *(required for Epic/GOG/Amazon)* | Fernet key for encrypted credential blobs |
| `NILE_BIN` | `nile` | Path or command name for Nile executable |
| `ADMIN_PASSWORD` | *(empty = disabled)* | Enable JWT auth with this password |
| `JWT_SECRET_KEY` | `change-me-in-production-please` | JWT signing secret |
| `CORS_ORIGINS` | `http://localhost:3000` | Comma-separated allowed origins |
| `SYNC_INTERVAL_HOURS` | `6` | Auto-sync interval (0 = disabled) |
| `DEBUG` | `false` | Enable debug logging |
| `NEXT_PUBLIC_API_URL` | `http://localhost:8000` | Backend URL for frontend |

---

## Project Structure

```
GameLibraryWebHub/
├── backend/
│   ├── alembic/              # Database migrations
│   ├── app/
│   │   ├── auth/             # Optional JWT auth
│   │   ├── connectors/       # Platform connectors (Steam + stubs)
│   │   ├── fts/              # FTS5 setup and management
│   │   ├── media/            # Cover image URL resolver
│   │   ├── models/           # SQLAlchemy models
│   │   ├── routers/          # FastAPI route handlers
│   │   ├── scheduler/        # APScheduler background jobs
│   │   ├── schemas/          # Pydantic v2 schemas
│   │   ├── services/         # Business logic layer
│   │   ├── config.py         # Settings (pydantic-settings)
│   │   ├── database.py       # Async SQLAlchemy engine
│   │   └── main.py           # FastAPI app factory
│   └── requirements.txt
├── frontend/
│   └── src/
│       ├── app/              # Next.js App Router pages
│       ├── components/       # React components
│       ├── hooks/            # Custom React hooks
│       └── lib/              # API client, types, utils
├── docker-compose.yml
├── Dockerfile.backend
├── Dockerfile.frontend
├── .env.example
└── README.md
```

---

## License

MIT
