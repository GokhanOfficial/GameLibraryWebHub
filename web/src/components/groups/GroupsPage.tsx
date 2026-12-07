import { Link } from '@tanstack/react-router'
import { Plus, Settings2, Users } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useGroups } from '@/api/groups'
import { useMe } from '@/api/queries'
import { Notice, Page } from '@/components/page/Page'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { formatDate } from '@/lib/format'
import { railInitials } from '@/lib/members'
import { CreateGroupDialog } from './CreateGroupDialog'

/** `/groups`: the groups I belong to, with a way to create one. */
export function GroupsPage() {
  const { t, i18n } = useTranslation()
  const locale = i18n.resolvedLanguage ?? 'en'
  const groups = useGroups()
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
