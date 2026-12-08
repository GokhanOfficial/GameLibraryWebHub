import {
  queryOptions,
  useMutation,
  useQuery,
  useQueryClient,
  type QueryClient,
} from '@tanstack/react-query'
import { api, ApiError, del, get, patch, post, put, setCsrfToken } from './client'
import type {
  GameDetail,
  InviteInfo,
  LibrarySnapshot,
  LibrarySummary,
  LoginBody,
  MeResponse,
  OidcCompleteSetupBody,
  OidcPendingSetup,
  RecentAddition,
  SetupBody,
  SetupStatus,
  SignupBody,
  StoreAccount,
  User,
  UserPatch,
} from './types'

export const keys = {
  me: ['me'] as const,
  setup: ['setup-status'] as const,
  oidcPending: ['oidc-pending'] as const,
  libraries: ['libraries'] as const,
  library: (scope: string) => ['library', scope] as const,
  recent: (scope: string) => ['recent', scope] as const,
  game: (id: number, scope: string) => ['game', id, scope] as const,
  accounts: ['accounts'] as const,
  invite: (token: string) => ['invite', token] as const,
  groups: ['groups'] as const,
  group: (id: number) => ['group', id] as const,
  groupInvites: (id: number) => ['group', id, 'invites'] as const,
  groupRequests: ['group-requests'] as const,
  sessions: ['sessions'] as const,
  adminUsers: ['admin', 'users'] as const,
  adminInvites: ['admin', 'invites'] as const,
  adminSettings: ['admin', 'settings'] as const,
  adminSync: ['admin', 'sync'] as const,
  adminGames: ['admin', 'games'] as const,
}

/** The signed-in user, or null when there is no session. */
export const meQuery = queryOptions({
  queryKey: keys.me,
  queryFn: async (): Promise<MeResponse | null> => {
    try {
      const res = await api<MeResponse>('/auth/me', { quiet401: true })
      setCsrfToken(res.csrfToken)
      return res
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        setCsrfToken(null)
        return null
      }
      throw err
    }
  },
  staleTime: 5 * 60_000,
})

export const setupStatusQuery = queryOptions({
  queryKey: keys.setup,
  queryFn: () => get<SetupStatus>('/setup/status'),
  staleTime: 5 * 60_000,
  // Nothing observes this inside the app; never collect it, or the route guard would block on a refetch.
  gcTime: Infinity,
})

export const oidcPendingQuery = queryOptions({
  queryKey: keys.oidcPending,
  queryFn: () => get<OidcPendingSetup>('/auth/oidc/pending'),
  retry: false,
})

export const librariesQuery = queryOptions({
  queryKey: keys.libraries,
  queryFn: () => get<LibrarySummary[]>('/libraries'),
  staleTime: 60_000,
})

export const libraryQuery = (scope: string) =>
  queryOptions({
    queryKey: keys.library(scope),
    queryFn: ({ signal }) => get<LibrarySnapshot>(`/libraries/${encodeURIComponent(scope)}`, signal),
    staleTime: 60_000,
  })

export const recentQuery = (scope: string) =>
  queryOptions({
    queryKey: keys.recent(scope),
    queryFn: ({ signal }) =>
      get<RecentAddition[]>(`/libraries/${encodeURIComponent(scope)}/recent`, signal),
    staleTime: 60_000,
  })

export const gameQuery = (id: number, scope: string) =>
  queryOptions({
    queryKey: keys.game(id, scope),
    queryFn: ({ signal }) =>
      get<GameDetail>(`/games/${id}?scope=${encodeURIComponent(scope)}`, signal),
    staleTime: 5 * 60_000,
    retry: false,
  })

export const accountsQuery = queryOptions({
  queryKey: keys.accounts,
  queryFn: () => get<StoreAccount[]>('/accounts'),
  staleTime: 15_000,
})

export const inviteQuery = (token: string) =>
  queryOptions({
    queryKey: keys.invite(token),
    queryFn: () => get<InviteInfo>(`/invites/${encodeURIComponent(token)}`),
    retry: false,
  })

export const useMe = () => useQuery(meQuery)
export const useLibraries = () => useQuery(librariesQuery)
export const useLibrary = (scope: string) => useQuery(libraryQuery(scope))
export const useRecent = (scope: string) => useQuery(recentQuery(scope))
export const useGameDetail = (id: number | null, scope: string) =>
  useQuery({ ...gameQuery(id ?? 0, scope), enabled: id !== null })

/** Polls while any account is syncing so the badge and spinner stay live. */
export const useAccounts = (enabled = true) =>
  useQuery({
    ...accountsQuery,
    enabled,
    refetchInterval: (q) => (q.state.data?.some((a) => a.syncing) ? 2500 : false),
  })

async function refreshMe(qc: QueryClient) {
  await qc.invalidateQueries({ queryKey: keys.me })
  await qc.fetchQuery({ ...meQuery, staleTime: 0 })
}

export function useLogin() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: LoginBody) => post<MeResponse>('/auth/login', body, true),
    onSuccess: async (session) => {
      setCsrfToken(session.csrfToken)
      await refreshMe(qc)
    },
  })
}

export function useSetup() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: SetupBody) => post<MeResponse>('/setup', body, true),
    onSuccess: async (session) => {
      setCsrfToken(session.csrfToken)
      qc.setQueryData<SetupStatus>(keys.setup, (prev) => ({
        needsSetup: false,
        setupTokenRequired: false,
        oidc: prev?.oidc,
      }))
      await refreshMe(qc)
    },
  })
}

export function useCompleteOidcSetup() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: OidcCompleteSetupBody) => post<MeResponse>('/auth/oidc/complete-setup', body, true),
    onSuccess: async (session) => {
      setCsrfToken(session.csrfToken)
      qc.setQueryData<SetupStatus>(keys.setup, (prev) => ({
        needsSetup: false,
        setupTokenRequired: false,
        oidc: prev?.oidc,
      }))
      await refreshMe(qc)
    },
  })
}

export function useSignup(token: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: SignupBody) =>
      post<MeResponse>(`/invites/${encodeURIComponent(token)}/signup`, body, true),
    onSuccess: async (session) => {
      setCsrfToken(session.csrfToken)
      await refreshMe(qc)
    },
  })
}

export function useAcceptInvite(token: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () =>
      post<{ group: { id: number; name: string } }>(`/invites/${encodeURIComponent(token)}/accept`),
    onSuccess: () => qc.invalidateQueries(),
  })
}

export function useLogout() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => post<void>('/auth/logout'),
    onSettled: () => {
      setCsrfToken(null)
      qc.clear()
    },
  })
}

export function useUpdateMe() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: UserPatch) => patch<{ user: User }>('/me', body),
    onSuccess: ({ user }) => {
      qc.setQueryData<MeResponse | null>(keys.me, (prev) => (prev ? { ...prev, user } : prev))
    },
  })
}

export function useSetHidden(gameId: number, scope: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (hidden: boolean) =>
      hidden ? put<void>(`/games/${gameId}/hidden`) : del<void>(`/games/${gameId}/hidden`),
    onMutate: async (hidden) => {
      const key = keys.game(gameId, scope)
      await qc.cancelQueries({ queryKey: key })
      const prev = qc.getQueryData<GameDetail>(key)
      if (prev) qc.setQueryData<GameDetail>(key, { ...prev, hiddenByMe: hidden })
      return { prev }
    },
    onError: (_err, _hidden, ctx) => {
      if (ctx?.prev) qc.setQueryData(keys.game(gameId, scope), ctx.prev)
    },
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: ['library'] })
      void qc.invalidateQueries({ queryKey: ['recent'] })
      void qc.invalidateQueries({ queryKey: ['game', gameId] })
    },
  })
}

/** Starts a manual sync for every account that is not on cooldown. */
export function useSyncAccounts() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async (accounts: StoreAccount[]) => {
      const now = Date.now()
      const due = accounts.filter(
        (a) =>
          !a.syncing &&
          a.status !== 'needs_reauth' &&
          (!a.manualSyncAvailableAt || Date.parse(a.manualSyncAvailableAt) <= now),
      )
      await Promise.allSettled(due.map((a) => post<void>(`/accounts/${a.id}/sync`)))
    },
    onSettled: () => qc.invalidateQueries({ queryKey: keys.accounts }),
  })
}
