// Groups and group invites.
import { queryOptions, useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { del, get, patch, post } from './client'
import { keys, meQuery } from './queries'
import type { Group, GroupJoinRequest, Invite, InviteCreateBody, InviteCreated } from './types'

export const groupsQuery = queryOptions({
  queryKey: keys.groups,
  queryFn: async () => (await get<{ groups: Group[] }>('/groups')).groups,
  staleTime: 30_000,
})

export const groupQuery = (id: number) =>
  queryOptions({
    queryKey: keys.group(id),
    queryFn: async () => (await get<{ group: Group }>(`/groups/${id}`)).group,
    staleTime: 15_000,
    retry: false,
  })

export const groupRequestsQuery = queryOptions({
  queryKey: keys.groupRequests,
  queryFn: async () => (await get<{ requests: GroupJoinRequest[] }>('/group-requests')).requests,
  staleTime: 30_000,
})

export const useGroups = () => useQuery(groupsQuery)
export const useGroup = (id: number) => useQuery(groupQuery(id))
export const useGroupRequests = (enabled = true) => useQuery({ ...groupRequestsQuery, enabled })

/** Membership changes reach the rail, the pooled library and the default group. */
function refreshAfterMembership(qc: QueryClient, groupId?: number) {
  void qc.invalidateQueries({ queryKey: keys.groups })
  if (groupId !== undefined) void qc.invalidateQueries({ queryKey: keys.group(groupId) })
  void qc.invalidateQueries({ queryKey: keys.libraries })
  void qc.invalidateQueries({ queryKey: ['library'] })
  void qc.invalidateQueries({ queryKey: ['recent'] })
  void qc.invalidateQueries({ queryKey: keys.giveaways })
}

/** The default group can move when I leave or lose a group, so the profile is refetched. */
function refreshMe(qc: QueryClient) {
  void qc.fetchQuery({ ...meQuery, staleTime: 0 })
}

export function useCreateGroup() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (name: string) => post<{ group: Group }>('/groups', { name }),
    onSuccess: () => {
      refreshAfterMembership(qc)
      refreshMe(qc) // the first group becomes the default (D4)
    },
  })
}

export function useRenameGroup(id: number) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (name: string) => patch<{ group: Group }>(`/groups/${id}`, { name }),
    onSuccess: ({ group }) => {
      qc.setQueryData(keys.group(id), group)
      void qc.invalidateQueries({ queryKey: keys.groups })
      void qc.invalidateQueries({ queryKey: keys.libraries })
      void qc.invalidateQueries({ queryKey: ['library'] })
    },
  })
}

export function useAddMember(id: number) {
  return useMutation({
    mutationFn: (username: string) => post<{ status: string }>(`/groups/${id}/members`, { username }),
  })
}

export function useAcceptGroupRequest() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (requestId: number) =>
      post<{ group: Group }>(`/group-requests/${requestId}/accept`),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: keys.groupRequests })
      refreshAfterMembership(qc)
      refreshMe(qc)
    },
  })
}

export function useDeclineGroupRequest() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (requestId: number) => post<void>(`/group-requests/${requestId}/decline`),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: keys.groupRequests })
    },
  })
}

export function useRemoveMember(id: number) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (userId: number) => del<void>(`/groups/${id}/members/${userId}`),
    onSuccess: (_void, userId) => {
      refreshAfterMembership(qc, id)
      const me = qc.getQueryData<{ user: { id: number } } | null>(keys.me)
      if (me?.user.id === userId) refreshMe(qc)
    },
  })
}

export function useTransferOwner(id: number) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (userId: number) => post<{ group: Group }>(`/groups/${id}/owner`, { userId }),
    onSuccess: ({ group }) => {
      qc.setQueryData(keys.group(id), group)
      void qc.invalidateQueries({ queryKey: keys.groups })
      void qc.invalidateQueries({ queryKey: keys.groupInvites(id) })
    },
  })
}

export function useDeleteGroup(id: number) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => del<void>(`/groups/${id}`),
    onSuccess: () => {
      qc.removeQueries({ queryKey: keys.group(id) })
      refreshAfterMembership(qc)
      refreshMe(qc)
    },
  })
}

export const useGroupInvites = (groupId: number, enabled: boolean) =>
  useQuery({
    queryKey: keys.groupInvites(groupId),
    queryFn: async () => (await get<{ invites: Invite[] }>(`/groups/${groupId}/invites`)).invites,
    enabled,
  })

export function useCreateGroupInvite(groupId: number) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: InviteCreateBody) => post<InviteCreated>(`/groups/${groupId}/invites`, body),
    onSuccess: () => void qc.invalidateQueries({ queryKey: keys.groupInvites(groupId) }),
  })
}

export function useRevokeGroupInvite(groupId: number) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (inviteId: number) => del<void>(`/groups/${groupId}/invites/${inviteId}`),
    onSuccess: () => void qc.invalidateQueries({ queryKey: keys.groupInvites(groupId) }),
  })
}
