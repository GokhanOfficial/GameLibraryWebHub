import { RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useAdminSync } from '@/api/admin'
import type { AccountStatus, AdminSyncAccount } from '@/api/types'
import { Notice, Section } from '@/components/page/Page'
import { StoreGlyph } from '@/components/store/StoreGlyph'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { accountProblem } from '@/lib/accounts'
import { formatAgo, formatDateTime } from '@/lib/format'

const TONE: Record<AccountStatus, 'ok' | 'warn' | 'danger'> = {
  ok: 'ok',
  warning: 'warn',
  needs_reauth: 'warn',
  error: 'danger',
}
const SEVERITY: Record<AccountStatus, number> = { error: 0, needs_reauth: 1, warning: 2, ok: 3 }

/** Every linked account on the instance, problems first. */
export function SyncTab() {
  const { t, i18n } = useTranslation()
  const locale = i18n.resolvedLanguage ?? 'en'
  const sync = useAdminSync()
  const rows = [...(sync.data ?? [])].sort(
    (a, b) =>
      SEVERITY[a.status] - SEVERITY[b.status] || a.userDisplayName.localeCompare(b.userDisplayName, locale),
  )
  const problems = rows.filter((r) => r.status !== 'ok').length

  return (
    <Section
      title={t('admin.sync.title')}
      lead={t('admin.sync.lead')}
      actions={
        <Button
          size="sm"
          variant="outline"
          disabled={sync.isFetching}
          className={sync.isFetching ? 'spin' : undefined}
          onClick={() => void sync.refetch()}
        >
          <RefreshCw size={14} strokeWidth={2.2} aria-hidden="true" />
          {t('admin.sync.refresh')}
        </Button>
      }
    >
      {sync.isPending ? (
        <Notice role="status">{t('common.loading')}</Notice>
      ) : sync.isError ? (
        <Notice role="alert">{t('admin.sync.error')}</Notice>
      ) : rows.length === 0 ? (
        <Notice>{t('admin.sync.none')}</Notice>
      ) : (
        <>
          <p className="sync-summary" role="status">
            {t('admin.sync.summary', { count: rows.length, problems })}
          </p>
          <div className="table-wrap">
            <table className="data">
              <thead>
                <tr>
                  <th scope="col">{t('admin.sync.user')}</th>
                  <th scope="col">{t('admin.sync.store')}</th>
                  <th scope="col">{t('admin.sync.status')}</th>
                  <th scope="col">{t('admin.sync.last')}</th>
                  <th scope="col" className="num">
                    {t('admin.sync.items')}
                  </th>
                  <th scope="col">{t('admin.sync.errorCol')}</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((r) => (
                  <SyncRow key={r.id} row={r} locale={locale} />
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}
    </Section>
  )
}

function SyncRow({ row: r, locale }: { row: AdminSyncAccount; locale: string }) {
  const { t } = useTranslation()
  const problem = accountProblem(t, r)
  return (
    <tr>
      <td data-label={t('admin.sync.user')}>
        <b>{r.userDisplayName}</b>
        <small>@{r.username}</small>
      </td>
      <td data-label={t('admin.sync.store')}>
        <span className="store-cell">
          <StoreGlyph store={r.store} size={15} decorative />
          <span>
            {t(`store.${r.store}.short`)}
            <small>{r.displayName}</small>
          </span>
        </span>
      </td>
      <td data-label={t('admin.sync.status')}>
        <Badge tone={r.syncing ? 'neutral' : TONE[r.status]}>
          {r.syncing ? t('accounts.syncingNow') : t(`accounts.badge.${r.status}`)}
        </Badge>
      </td>
      <td data-label={t('admin.sync.last')} title={r.lastSyncAt ? formatDateTime(r.lastSyncAt, locale) : undefined}>
        {formatAgo(r.lastSyncAt, t, locale)}
      </td>
      <td data-label={t('admin.sync.items')} className="num">
        {r.itemCount}
      </td>
      <td data-label={t('admin.sync.errorCol')} className="err-cell">
        {problem ? (
          <>
            <b>{problem.title}</b>
            {r.lastError && r.status === 'error' && <small>{r.lastError}</small>}
          </>
        ) : (
          <span className="dim">—</span>
        )}
      </td>
    </tr>
  )
}
