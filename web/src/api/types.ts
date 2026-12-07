// Types for the JSON API described in docs/api.md. Keep in sync with the backend.

export type Store = 'steam' | 'epic' | 'gog' | 'amazon'
export const STORES: readonly Store[] = ['steam', 'epic', 'gog', 'amazon']

export type Theme = 'light' | 'dark' | 'system'
export type Locale = 'en' | 'tr'

export type User = {
  id: number
  username: string
  displayName: string
  role: 'admin' | 'user'
  locale: Locale | null
  theme: Theme
  avatarHue: number
  defaultGroupId: number | null
}

export type MeResponse = { user: User; csrfToken: string }
export type SetupStatus = { needsSetup: boolean }

export type Member = {
  userId: number
  displayName: string
  avatarHue: number
  gameCount: number
}

export type LibrarySummary = {
  /** "me" or "group-12" */
  scope: string
  kind: 'personal' | 'group'
  groupId: number | null
  name: string
  members: Member[]
  gameCount: number
}

export type GameOwner = { userId: number; stores: Store[] }

export type GameCard = {
  id: number
  title: string
  sortTitle: string
  coverUrl: string | null
  heroUrl: string | null
  owners: GameOwner[]
  mine: boolean
  myStores: Store[]
  playtimeMinutes: number | null
  lastPlayedAt: string | null
  genres: string[]
  releaseYear: number | null
}

export type LibrarySnapshot = {
  summary: LibrarySummary
  games: GameCard[]
  generatedAt: string
}

export type RecentPlay = {
  gameId: number
  title: string
  heroUrl: string | null
  userId: number
  lastPlayedAt: string
}

export type OwnerEntry = {
  store: Store
  accountName: string | null
  playtimeMinutes: number | null
  lastPlayedAt: string | null
  launchUrl: string | null
}

export type DetailOwner = {
  userId: number
  displayName: string
  avatarHue: number
  entries: OwnerEntry[]
}

export type GameDetail = Omit<GameCard, 'owners'> & {
  owners: DetailOwner[]
  summary: string | null
  releaseDate: string | null
  storeLinks: { store: Store; url: string }[]
  hiddenByMe: boolean
}

export type AccountStatus = 'ok' | 'warning' | 'needs_reauth' | 'error'

export type StoreAccount = {
  id: number
  store: Store
  displayName: string
  status: AccountStatus
  statusCode: string | null
  lastError: string | null
  lastSyncAt: string | null
  lastSuccessAt: string | null
  syncing: boolean
  itemCount: number
  manualSyncAvailableAt: string | null
  hasOwnApiKey: boolean
}

export type InviteInfo = {
  kind: 'instance' | 'group'
  groupName: string | null
  valid: boolean
}

export type LoginBody = { username: string; password: string }
export type SetupBody = { username: string; displayName: string; password: string }
export type SignupBody = SetupBody
export type UserPatch = Partial<
  Pick<User, 'displayName' | 'locale' | 'theme' | 'avatarHue' | 'defaultGroupId'>
>

export type ApiErrorBody = { error: { code: string; message: string } }

// ---- Store account linking ----

export type LinkMode = 'redirect' | 'paste'

export type LinkStart = {
  flowId: string
  mode: LinkMode
  url: string
  /** i18n key for paste instructions, e.g. "epic.authorization_code". */
  pasteHint: string | null
}

export type LinkCompleteBody = { flowId: string; input: string }

// ---- Groups and invites ----

export type GroupRole = 'owner' | 'member'

export type GroupMember = {
  userId: number
  displayName: string
  avatarHue: number
  role: GroupRole
  joinedAt: string
}

export type Group = {
  id: number
  name: string
  /** My role in this group. */
  role: GroupRole
  memberCount: number
  createdAt: string
  joinedAt: string
  /** Present on single-group responses only. */
  members?: GroupMember[]
}

export type InviteStatus = 'active' | 'expired' | 'revoked' | 'used'

export type Invite = {
  id: number
  status: InviteStatus
  maxUses: number
  useCount: number
  expiresAt: string
  revokedAt: string | null
  createdAt: string
  createdBy: string
}

export type InviteCreateBody = { maxUses: number; expiresInHours: number }
/** The URL is returned once, at creation. */
export type InviteCreated = { url: string; invite: Invite }

// ---- Sessions and admin ----

export type SessionInfo = {
  id: number
  createdAt: string
  lastSeenAt: string
  expiresAt: string
  userAgent: string
  current: boolean
}

export type PasswordChangeBody = { currentPassword: string; newPassword: string }

export type AdminUser = {
  id: number
  username: string
  displayName: string
  role: 'admin' | 'user'
  avatarHue: number
  invitedBy: number | null
  createdAt: string
  disabled: boolean
  disabledAt: string | null
  groupCount: number
}

export type AdminUserPatch = { role?: 'admin' | 'user'; disabled?: boolean }

export type SettingSource = 'env' | 'db' | 'default'

/** A plain value, or `{set}` for secrets (the secret itself is never sent). */
export type SettingValue = string | number | boolean | null | { set: boolean }

export type SettingEntry = { value: SettingValue; locked: boolean; source: SettingSource }
export type AdminSettings = Record<string, SettingEntry>

/**
 * One row of the admin sync overview. docs/api.md only says "accounts with
 * status"; this shape follows StoreAccount plus the owner. See the F5b report.
 */
export type AdminSyncAccount = {
  id: number
  userId: number
  username: string
  displayName: string
  store: Store
  accountName: string
  status: AccountStatus
  statusCode: string | null
  lastError: string | null
  lastSyncAt: string | null
  lastSuccessAt: string | null
  syncing: boolean
  itemCount: number
}
