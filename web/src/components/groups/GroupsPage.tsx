import { Link } from '@tanstack/react-router'
import { Check, Plus, Settings2, Users, X } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  useAcceptGroupRequest,
  useDeclineGroupRequest,
  useGroupRequests,
  useGroups,
} from '@/api/groups'
import { useMe } from '@/api/queries'
import type { GroupJoinRequest } from '@/api/types'
import { Avatar } from '@/components/member/Avatar'
import { Notice, Page, Section } from '@/components/page/Page'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { useToast } from '@/components/ui/toast'
import { errorText } from '@/lib/errors'
import { formatAgo, formatDate, formatDateTime } from '@/lib/format'
import { railInitials } from '@/lib/members'
import { CreateGroupDialog } from './CreateGroupDialog'

/** `/groups`: incoming join invitations and the groups I belong to, with a way to create one. */
export function GroupsPage() {
  const { t, i18n } = useTranslation()
  const locale = i18n.resolvedLanguage ?? 'en'
  const groups = useGroups()
  const requests = useGroupRequests()
  const me = useMe().data?.user
  const [creating, setCreating] = useState(false)

  return (
    <Page
      title={t('groups.page.title')}
      lead={t('groups.page.lead')}
      actions={
        <Button onClick={() => setCreating(true)}>
          <Plus size={16} strokeWidth={2.4} aria-hidden="true" />
          {t('groups.create.open')}
        </Button>
      }
    >
      {requests.data && requests.data.length > 0 && (
        <IncomingRequestsSection requests={requests.data} onRefresh={() => void requests.refetch()} />
      )}
      {groups.isPending ? (
        <Notice role="status">{t('common.loading')}</Notice>
      ) : groups.isError ? (
        <Notice role="alert">
          {t('groups.page.error')}{' '}
          <button type="button" className="linklike" onClick={() => void groups.refetch()}>
            {t('common.retry')}
          </button>
        </Notice>
      ) : groups.data.length === 0 ? (
        <div className="empty-card">
          <Users size={30} strokeWidth={1.8} aria-hidden="true" />
          <b>{t('groups.page.emptyTitle')}</b>
          <p>{t('groups.page.emptyBody')}</p>
          <Button onClick={() => setCreating(true)}>
            <Plus size={16} strokeWidth={2.4} aria-hidden="true" />
            {t('groups.create.open')}
          </Button>
        </div>
      ) : (
        <ul className="group-list">
          {groups.data.map((g) => (
            <li key={g.id} className="group-card">
              <span className="sq" aria-hidden="true">
                {railInitials(g.name)}
              </span>
              <div className="group-main">
                <h2>{g.name}</h2>
                <p>
                  {t('groups.members', { count: g.memberCount })}
                  <span aria-hidden="true"> · </span>
                  {t('groups.since', { date: formatDate(g.joinedAt, locale) })}
                </p>
                <div className="group-badges">
                  <Badge tone={g.role === 'owner' ? 'accent' : 'neutral'}>{t(`groups.role.${g.role}`)}</Badge>
                  {me?.defaultGroupId === g.id && <Badge tone="ok">{t('groups.default')}</Badge>}
                </div>
              </div>
              <div className="group-acts">
                <Button asChild size="sm" variant="outline">
                  <Link to="/l/$scope" params={{ scope: `group-${g.id}` }} search={{}}>
                    {t('groups.openLibrary')}
                  </Link>
                </Button>
                <Button asChild size="sm">
                  <Link to="/groups/$id" params={{ id: String(g.id) }}>
                    <Settings2 size={14} strokeWidth={2.2} aria-hidden="true" />
                    {g.role === 'owner' ? t('groups.manage') : t('groups.view')}
                    <span className="sr-only-v"> {g.name}</span>
                  </Link>
                </Button>
              </div>
            </li>
          ))}
        </ul>
      )}
      <CreateGroupDialog open={creating} onOpenChange={setCreating} />
    </Page>
  )
}

function IncomingRequestsSection({
  requests,
  onRefresh,
}: {
  requests: GroupJoinRequest[]
  onRefresh: () => void
}) {
  const { t, i18n } = useTranslation()
  const locale = i18n.resolvedLanguage ?? 'en'
  const toast = useToast()
  const accept = useAcceptGroupRequest()
  const decline = useDeclineGroupRequest()
  const [busyId, setBusyId] = useState<number | null>(null)

  const handleAccept = (req: GroupJoinRequest) => {
    setBusyId(req.id)
    accept.mutate(req.id, {
      onSuccess: () => toast(t('groups.requests.accepted', { group: req.groupName })),
      onError: (err) => {
        toast(errorText(t, err), 'error')
        onRefresh()
      },
      onSettled: () => setBusyId(null),
    })
  }

  const handleDecline = (req: GroupJoinRequest) => {
    setBusyId(req.id)
    decline.mutate(req.id, {
      onSuccess: () => toast(t('groups.requests.declined', { group: req.groupName })),
      onError: (err) => {
        toast(errorText(t, err), 'error')
        onRefresh()
      },
      onSettled: () => setBusyId(null),
    })
  }

  return (
    <Section title={t('groups.requests.title')} lead={t('groups.requests.lead')}>
      <ul className="rows" aria-label={t('groups.requests.title')}>
        {requests.map((req) => {
          const busy = busyId === req.id
          return (
            <li key={req.id} className="row-item">
              <Avatar name={req.invitedBy.displayName} hue={req.invitedBy.avatarHue} size={40} decorative />
              <div className="row-main">
                <div className="row-title">
                  <b>{req.groupName}</b>
                </div>
                <p className="row-sub" title={formatDateTime(req.createdAt, locale)}>
                  {t('groups.requests.by', {
                    name: req.invitedBy.displayName,
                    when: formatAgo(req.createdAt, t, locale),
                  })}
                </p>
              </div>
              <div className="row-acts">
                <Button size="sm" disabled={busy} onClick={() => handleAccept(req)}>
                  <Check size={14} strokeWidth={2.4} aria-hidden="true" />
                  {t('groups.requests.accept')}
                  <span className="sr-only-v"> {req.groupName}</span>
                </Button>
                <Button size="sm" variant="outline" disabled={busy} onClick={() => handleDecline(req)}>
                  <X size={14} strokeWidth={2.4} aria-hidden="true" />
                  {t('groups.requests.decline')}
                  <span className="sr-only-v"> {req.groupName}</span>
                </Button>
              </div>
            </li>
          )
        })}
      </ul>
    </Section>
  )
}
