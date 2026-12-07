# HTTP API contract

JSON over `/api/v1`. This is the contract between the Go backend and the React app; change both sides together. Conventions are in [architecture.md](architecture.md#http-api): session cookie, `X-CSRF-Token` on unsafe methods, errors as `{"error":{"code","message"}}`, timestamps as RFC 3339 strings in JSON, ids as numbers. Image URLs in responses are already rewritten to the signed `/img/...` proxy.

`Store` is one of `"steam" | "epic" | "gog" | "amazon"`.

## Library loading model

A library (personal or group) is returned as one snapshot and filtered, sorted and counted in the browser. Libraries are a few thousand games at most, the payload is small after compression, and client-side filtering keeps filter counts and keyboard navigation instant. The snapshot carries a weak `ETag` (a hash of the content, so it changes when anything visible to the caller changes, including hiding a game); clients revalidate with `If-None-Match` and get `304`. Snapshots are sent `Cache-Control: private, no-cache` (they depend on the caller) and gzip-compressed when the client accepts it. List endpoints (`/libraries`, `/libraries/{scope}/recent`, `/accounts`, `/admin/sync`) return bare JSON arrays. A scope the caller may not read (unknown group, not a member, malformed) is always `404 not_found`.

## Session and profile

| Method | Path | Notes |
|---|---|---|
| GET | `/setup/status` | `{needsSetup}` |
| POST | `/setup` | `{username, displayName, password}`; first user becomes admin |
| POST | `/auth/login` | `{username, password}` |
| POST | `/auth/logout` | |
| GET | `/auth/me` | `{user: User, csrfToken}` |
| POST | `/auth/password` | `{currentPassword, newPassword}`; revokes other sessions |
| GET | `/auth/sessions` | own sessions, `current: true` on this one |
| DELETE | `/auth/sessions/{id}` | |
| PATCH | `/me` | any of `displayName, locale, theme, avatarHue, defaultGroupId` |

```ts
type User = {
  id: number; username: string; displayName: string;
  role: "admin" | "user"; locale: "en" | "tr" | null;
  theme: "light" | "dark" | "system"; avatarHue: number;
  defaultGroupId: number | null;
};
```

## Libraries and games

| Method | Path | Notes |
|---|---|---|
| GET | `/libraries` | `LibrarySummary[]`: personal first, then groups |
| GET | `/libraries/{scope}` | `LibrarySnapshot`; `scope` is `me` or `group-{id}` |
| GET | `/libraries/{scope}/recent` | `RecentPlay[]`, newest first, max 20 |
| GET | `/games/{id}?scope=` | `GameDetail` as seen from that scope |
| PUT | `/games/{id}/hidden` | hide from my group views |
| DELETE | `/games/{id}/hidden` | unhide |

```ts
type Member = { userId: number; displayName: string; avatarHue: number; gameCount: number };

type LibrarySummary = {
  scope: string;                    // "me" | "group-12"
  kind: "personal" | "group";
  groupId: number | null;
  name: string;                     // group name; personal is localized by the client
  members: Member[];                // personal: just me
  gameCount: number;
};

type GameCard = {
  id: number;
  title: string;
  sortTitle: string;
  coverUrl: string | null;          // portrait
  heroUrl: string | null;           // landscape
  owners: { userId: number; stores: Store[] }[];
  mine: boolean;                    // I own it in at least one store
  myStores: Store[];
  playtimeMinutes: number | null;   // sum over owners in scope; null if no store reports it
  lastPlayedAt: string | null;      // latest over owners in scope
  genres: string[];
  releaseYear: number | null;
};

type LibrarySnapshot = {
  summary: LibrarySummary;
  games: GameCard[];
  generatedAt: string;
};

type RecentPlay = {
  gameId: number; title: string; heroUrl: string | null;
  userId: number; lastPlayedAt: string;
};

type OwnerEntry = {
  store: Store;
  accountName: string | null;       // only for my own accounts
  playtimeMinutes: number | null;
  lastPlayedAt: string | null;
  launchUrl: string | null;         // only for my own entries
};

type GameDetail = GameCard & {
  summary: string | null;
  releaseDate: string | null;
  owners: { userId: number; displayName: string; avatarHue: number; entries: OwnerEntry[] }[];
  storeLinks: { store: Store; url: string }[];
  hiddenByMe: boolean;
};
```

Filters the client implements on `games`: ownership (`all`, `mine`, `missing` = in group but not mine, `everyone` = every member owns it), stores (any of), owners (any of), text search on title, sort by `title`, `recent`, `playtime`.

## Store accounts

| Method | Path | Notes |
|---|---|---|
| GET | `/accounts` | `StoreAccount[]` (mine) |
| POST | `/accounts/link/{store}` | `LinkStart` |
| POST | `/accounts/link/{store}/complete` | `{flowId, input}` for paste flows; returns `StoreAccount` |
| GET | `/accounts/link/steam/callback?flow=` | Steam OpenID return URL. Needs the session cookie; always answers `303` to the SPA: `/accounts?linked=steam` or `/accounts?error=<code>` |
| POST | `/accounts/{id}/sync` | 202 with the `StoreAccount` (`syncing`); 429 `sync_cooldown` with `retryAfter` (seconds, also `Retry-After`) during the 5-minute cooldown |
| PUT | `/accounts/{id}/steam-api-key` | `{apiKey}`; validated against Steam before saving; returns the `StoreAccount` and starts a sync |
| DELETE | `/accounts/{id}/steam-api-key` | returns the `StoreAccount` and starts a sync |
| DELETE | `/accounts/{id}` | 204; unlinks (Amazon devices are deregistered best effort) and deletes credentials and ownerships |

Link flow details. `POST /accounts/link/{store}` replaces any open flow of that store. A flow lives 15 minutes, belongs to the user who started it and is single-use (the Steam callback consumes it at once; a paste flow ends on success or any error except `invalid_input`, so a mistyped paste can be retried). `complete` answers with the `StoreAccount` and starts the first sync. Paste endpoint errors: `400 invalid_input`, `400 link_expired`, `400 wrong_flow` (Steam has no paste step), `409 account_linked_elsewhere`, `429 rate_limited`, `502 upstream_error`. Callback `error` codes: `session_required`, `link_expired`, `invalid_input`, `account_linked_elsewhere`, `store_unavailable`, `link_failed`. Steam linking is available only when `GGL_BASE_URL` is set (`400 store_unavailable` otherwise). API key errors: `400 invalid_api_key`, `400 api_key_cannot_read_library`, `400 not_steam_account`.

Account `status` / `statusCode`: `ok`; `warning` with `private_profile` (library hidden) or `empty_fetch` (the store returned nothing, existing data kept); `needs_reauth` with `needs_reauth` or `credentials_unreadable`; `error` with `sync_failed` or `store_unavailable`. `lastError` is a fixed user-safe sentence, never store error text.

```ts
type StoreAccount = {
  id: number; store: Store; displayName: string;
  status: "ok" | "warning" | "needs_reauth" | "error";
  statusCode: string | null;        // e.g. "private_profile", "empty_fetch"
  lastError: string | null;
  lastSyncAt: string | null; lastSuccessAt: string | null;
  syncing: boolean; itemCount: number;
  manualSyncAvailableAt: string | null;
  hasOwnApiKey: boolean;            // Steam only
};

type LinkStart = {
  flowId: string;
  mode: "redirect" | "paste";
  url: string;
  pasteHint: string | null;         // i18n key for paste instructions
};
```

## Groups and invites

| Method | Path | Notes |
|---|---|---|
| GET | `/groups` | my groups with my role |
| POST | `/groups` | `{name}`; creator becomes owner |
| GET | `/groups/{id}` | members with roles |
| PATCH | `/groups/{id}` | owner: `{name}` |
| DELETE | `/groups/{id}` | owner only |
| POST | `/groups/{id}/members` | owner: `{username}` adds an existing user |
| DELETE | `/groups/{id}/members/{userId}` | owner removes, or a member leaves (own id); the owner must transfer first |
| POST | `/groups/{id}/owner` | owner: `{userId}` transfers ownership |
| GET | `/groups/{id}/invites` | owner |
| POST | `/groups/{id}/invites` | owner: `{maxUses, expiresInHours}` returns `{url}` once |
| DELETE | `/groups/{id}/invites/{inviteId}` | owner |
| GET | `/invites/{token}` | public: `{kind, groupName, valid}` |
| POST | `/invites/{token}/accept` | signed in: join the invite's group |
| POST | `/invites/{token}/signup` | `{username, displayName, password}`; creates the account, joins the group for group invites, signs in |

A user's first joined group becomes their `defaultGroupId` when it is null.

## Admin

| Method | Path | Notes |
|---|---|---|
| GET | `/admin/users` | |
| PATCH | `/admin/users/{id}` | `{role?, disabled?}`; cannot demote or disable the last admin |
| DELETE | `/admin/users/{id}` | |
| GET / POST | `/admin/invites` | instance invites; POST returns `{url}` once |
| DELETE | `/admin/invites/{id}` | |
| GET | `/admin/settings` | `{key: {value, locked, source}}` |
| PATCH | `/admin/settings` | unlocked keys only |
| GET | `/admin/sync` | every store account with its status, for the sync overview; see `AdminSyncAccount` below |
| POST | `/admin/games/merge` | `{targetId, sourceIds}`; locks the moved products |
| POST | `/admin/products/{id}/split` | moves a product to a new canonical game and locks it |

```ts
type AdminSyncAccount = {
  id: number; userId: number; username: string; userDisplayName: string;
  store: Store; displayName: string;
  status: "ok" | "warning" | "needs_reauth" | "error"; statusCode: string | null;
  lastError: string | null; lastSyncAt: string | null; lastSuccessAt: string | null;
  nextSyncAt: string; itemCount: number; syncing: boolean;
};
```
