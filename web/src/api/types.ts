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
