# HTTP API contract

JSON over `/api/v1`. This is the contract between the Go backend and the React app; change both sides together. Conventions are in [architecture.md](architecture.md#http-api): session cookie (`__Host-ggl_session` over https, `ggl_session` over plain-http development; clients never read it), `X-CSRF-Token` on unsafe methods (take the value from the `csrfToken` field of `/auth/me` and the login, setup and sign-up responses, not from a cookie), errors as `{"error":{"code","message"}}`, timestamps as RFC 3339 strings in JSON, ids as numbers. Image URLs in responses are already rewritten to the signed `/img/...` proxy.

`Store` is one of `"steam" | "epic" | "gog" | "amazon"`.

## Library loading model

A library (personal or group) is returned as one snapshot and filtered, sorted and counted in the browser. Libraries are a few thousand games at most, the payload is small after compression, and client-side filtering keeps filter counts and keyboard navigation instant. The snapshot carries a weak `ETag` (a hash of the content, so it changes when anything visible to the caller changes, including hiding a game); clients revalidate with `If-None-Match` and get `304`. Snapshots are sent `Cache-Control: private, no-cache` (they depend on the caller) and gzip-compressed when the client accepts it. List endpoints (`/libraries`, `/libraries/{scope}/recent`, `/accounts`, `/admin/sync`) return bare JSON arrays. A scope the caller may not read (unknown group, not a member, malformed) is always `404 not_found`.

## Session and profile

| Method | Path | Notes |
|---|---|---|
| GET | `/setup/status` | `{needsSetup, setupTokenRequired}` (`setupTokenRequired` is true only while setup is open and the operator set `GGL_SETUP_TOKEN`) |
| POST | `/setup` | `{username, displayName, password, setupToken?}`; first user becomes admin; `403 setup_token_invalid` when a token is required and missing or wrong (checked after `409 already_set_up`; guesses are rate-limited, `429`) |
| POST | `/auth/login` | `{username, password}`; `401 invalid_credentials`; `429 rate_limited` with `Retry-After` (also for a burst of parallel attempts beyond the allowed budget); `503 server_busy` with `Retry-After` when no password-hash slot frees up within 3 s |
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

Responses are objects with a named envelope (`{"groups": [...]}`, `{"group": {...}}`, `{"invites": [...]}`, `{"users": [...]}`), like `/auth/sessions`. Non-members get `404 not_found` for every group resource; members who are not the owner get `403 forbidden` for owner actions.

| Method | Path | Notes |
|---|---|---|
| GET | `/groups` | `{groups: Group[]}`, join order, each with my role and `memberCount` |
| POST | `/groups` | `{name}` (1 to 64 chars); creator becomes owner; 201 `{group}` |
| GET | `/groups/{id}` | `{group}` with `members`; members only |
| PATCH | `/groups/{id}` | owner: `{name}`; returns `{group}` |
| DELETE | `/groups/{id}` | owner only; 204 |
| POST | `/groups/{id}/members` | owner: `{username}` adds an existing, enabled user; 201 `{group}`; `user_not_found` 404, `already_member` 409 |
| DELETE | `/groups/{id}/members/{userId}` | owner removes, or any member leaves (own id); the owner gets `owner_must_transfer` 409 unless alone, in which case the group is deleted; 204 |
| POST | `/groups/{id}/owner` | owner: `{userId}` transfers ownership to a member; the old owner stays a member; returns `{group}`; `member_not_found` 404, `already_owner` 409 |
| GET | `/groups/{id}/invites` | owner: `{invites: Invite[]}` (never tokens) |
| POST | `/groups/{id}/invites` | owner: `{maxUses (1-50), expiresInHours (1-720)}`; 201 `{url, invite}`; the URL is shown once |
| DELETE | `/groups/{id}/invites/{inviteId}` | owner; idempotent; 204 |
| GET | `/invites/{token}` | public: `{kind, groupName, valid}`; every invalid link is `{null, null, false}` |
| POST | `/invites/{token}/accept` | signed in: join the invite's group, 200 `{group: {id, name}}`; instance invites give `instance_invite` 409 |
| POST | `/invites/{token}/signup` | `{username, displayName, password}`; creates the account (`invitedBy` recorded), joins the group for group invites, signs in; 201 `{user, csrfToken}` |

```ts
type Group = {
  id: number; name: string; role: "owner" | "member";   // my role
  memberCount: number; createdAt: string; joinedAt: string;
  members?: { userId: number; displayName: string; avatarHue: number;
              role: "owner" | "member"; joinedAt: string }[];  // GET/POST/PATCH single group
};
type Invite = {
  id: number; status: "active" | "expired" | "revoked" | "used";
  maxUses: number; useCount: number; expiresAt: string;
  revokedAt: string | null; createdAt: string; createdBy: string;
  kind: "instance" | "group";
  groupId: number | null;        // group invites
  groupName: string | null;      // set by GET /admin/invites?kind=group|all
};
```

Invite URLs are `GGL_BASE_URL` + `/invite/<token>` (the path alone when no base URL is configured). A dead link (unknown, expired, revoked, used up) is `404 invite_invalid` on accept and signup. Failed attempts count against a per-IP budget of their own (`429 rate_limited`), separate from login's, so spraying invite links cannot lock logins out. An invite is only usable while its creator still holds the authority it was minted with: a group invite needs a creator who still exists, is enabled and still owns the group; an instance invite needs an enabled admin. Otherwise it behaves like a dead link (`404 invite_invalid`, preview `valid: false`). Disabling or deleting a user revokes their invites; transferring a group's ownership (or deleting its owner) revokes that group's invites, so the new owner creates fresh ones.

Default group (D4): a user's first joined group becomes `defaultGroupId` when it is null. When they leave, are removed from, or lose (group deleted) their default group, it moves to their earliest-joined remaining group, or null. `PATCH /me` accepts `defaultGroupId` (a group I belong to, or null); anything else is `400 default_group_invalid`.

## Admin

All admin routes need the admin role (`403 forbidden` otherwise).

| Method | Path | Notes |
|---|---|---|
| GET | `/admin/users` | `{users: AdminUser[]}` |
| PATCH | `/admin/users/{id}` | `{role?, disabled?}`; `last_admin` 409 for the last enabled admin (demote or disable), `cannot_disable_self` 409; disabling revokes the user's sessions and invites |
| DELETE | `/admin/users/{id}` | 204; `cannot_delete_self` / `last_admin` 409; their linked store accounts are unlinked at the stores first where the connector supports it (best effort, failures are logged); groups they own pass to the longest-standing other member, or are deleted when nobody else is in them |
| GET | `/admin/invites` | `{invites}`; `?kind=instance` (default, as before), `group` or `all`; other values `400 invite_kind_invalid`. Group invites show their group |
| POST | `/admin/invites` | instance invite `{maxUses, expiresInHours}`; 201 `{url, invite}` once |
| DELETE | `/admin/invites/{id}` | revokes any invite, instance or group; idempotent; 204; unknown id `404 not_found` |
| GET | `/admin/settings` | `{[key]: {value, locked, source}}`; `source` is `env`, `file`, `db` or `default` |
| PATCH | `/admin/settings` | `{[key]: value \| null}`; null resets to the default; unknown key `unknown_setting` 400, invalid value `setting_invalid` 400, env-set or env-only key `setting_locked` 409; all-or-nothing |

```ts
type AdminUser = {
  id: number; username: string; displayName: string; role: "admin" | "user";
  avatarHue: number; invitedBy: number | null; createdAt: string;
  disabled: boolean; disabledAt: string | null; groupCount: number;
};
```

Settings keys: `sync.interval` (duration string such as `"12h"`, 15m to 720h, editable, set by `GGL_SYNC_INTERVAL` or the `sync_interval` config file key), `igdb.client_id` (env only), `steam.api_key` and `igdb.client_secret` (secrets, env only; value is `{"set": boolean}`, never the secret). Precedence is environment > config file > admin panel > default, so a key set by the environment or the file reports that `source` and is `locked`, and PATCH returns `setting_locked` for it. Env-only keys always report `env` and are `locked`. A panel change to `sync.interval` applies to the next scheduled sync without a restart.

Sync and catalog routes:

| Method | Path | Notes |
|---|---|---|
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
