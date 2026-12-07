// Password and session management for the signed-in user.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { del, get, post } from './client'
import { keys } from './queries'
import type { PasswordChangeBody, SessionInfo } from './types'

export const useSessions = () =>
  useQuery({
    queryKey: keys.sessions,
    queryFn: async () => (await get<{ sessions: SessionInfo[] }>('/auth/sessions')).sessions,
  })

export function useRevokeSession() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => del<void>(`/auth/sessions/${id}`),
    onSuccess: (_void, id) =>
      qc.setQueryData<SessionInfo[]>(keys.sessions, (prev) => prev?.filter((s) => s.id !== id)),
    onSettled: () => void qc.invalidateQueries({ queryKey: keys.sessions }),
  })
}

export function useChangePassword() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: PasswordChangeBody) => post<void>('/auth/password', body),
    // Other sessions are revoked server-side.
    onSuccess: () => void qc.invalidateQueries({ queryKey: keys.sessions }),
  })
}
