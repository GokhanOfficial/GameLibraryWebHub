import { Link, useRouterState } from '@tanstack/react-router'
import { RefreshCw } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useAccounts, useSyncAccounts } from '@/api/queries'
import type { StoreAccount } from '@/api/types'
import { StoreGlyph } from '@/components/store/StoreGlyph'
import { Button } from '@/components/ui/button'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { MOBILE_QUERY, useMediaQuery } from '@/hooks/use-media-query'
import { accountProblem } from '@/lib/accounts'
import { formatAgo } from '@/lib/format'

function hasAccountIssue(accounts: StoreAccount[] | undefined): boolean {
  return Boolean(accounts?.some((a) => a.status !== 'ok'))
}

/** Rail button plus flyout listing the user's store accounts and a Sync action. */
export function AccountsPopover() {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const mobile = useMediaQuery(MOBILE_QUERY)
  const { data: accounts } = useAccounts()
  const sync = useSyncAccounts()
  const issue = hasAccountIssue(accounts)
  const onPage = useRouterState({ select: (s) => s.location.pathname.startsWith('/accounts') })
  const syncing = sync.isPending || Boolean(accounts?.some((a) => a.syncing))

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <button type="button" className="rbtn" aria-haspopup="dialog" aria-current={onPage ? 'page' : undefined} aria-label={issue ? t('accounts.triggerIssue') : t('accounts.title')}>
          <span className="sq">
            <RefreshCw size={18} strokeWidth={1.9} aria-hidden="true" />
          </span>
          <span className="label">{t('rail.accounts')}</span>
          {issue && <span className="badge" aria-hidden="true" />}
        </button>
      </PopoverTrigger>
      <PopoverContent
        className="flyout"
        side={mobile ? 'top' : 'right'}
        align={mobile ? 'center' : 'end'}
        sideOffset={mobile ? 12 : 14}
        collisionPadding={12}
        aria-label={t('accounts.title')}
      >
        <h3>{t('accounts.title')}</h3>
        <p>{t('accounts.subtitle')}</p>
        {accounts && accounts.length > 0 ? (
          <ul className="accs">
            {accounts.map((a) => (
              <AccountRow
                key={a.id}
                account={a}
                showName={accounts.filter((x) => x.store === a.store).length > 1}
                onNavigate={() => setOpen(false)}
              />
            ))}
          </ul>
        ) : (
          <div className="accs-empty">{accounts ? t('accounts.none') : t('accounts.loading')}</div>
        )}
        <Button
          className={`w-full${syncing ? ' spin' : ''}`}
          disabled={syncing || !accounts || accounts.length === 0}
          onClick={() => accounts && sync.mutate(accounts)}
        >
          <RefreshCw size={16} strokeWidth={2} aria-hidden="true" />
          {syncing ? t('accounts.syncing') : t('accounts.sync')}
        </Button>
        <Link to="/accounts" search={{}} className="flyout-link" onClick={() => setOpen(false)}>
          {t('accounts.manage')}
        </Link>
      </PopoverContent>
    </Popover>
  )
}

function AccountRow({
  account: a,
  showName,
  onNavigate,
}: {
  account: StoreAccount
  showName: boolean
  onNavigate: () => void
}) {
  const { t, i18n } = useTranslation()
  const locale = i18n.resolvedLanguage ?? 'en'
  const ok = a.status === 'ok'
  let status: string
  if (a.syncing) status = t('accounts.syncingNow')
  else if (ok) status = t('accounts.synced', { when: formatAgo(a.lastSuccessAt ?? a.lastSyncAt, t, locale) })
  else status = accountProblem(t, a)?.title ?? ''

  return (
    <li className={ok || a.syncing ? '' : 'bad'}>
      <span className="gl">
        <StoreGlyph store={a.store} size={18} decorative />
      </span>
      <span>
        <b>
          {t(`store.${a.store}.name`)}
          {showName ? ` · ${a.displayName}` : ''}
        </b>
        <small>{status}</small>
      </span>
      {ok || a.syncing ? (
        <span className="st" aria-label={ok ? t('accounts.ok') : undefined}>
          {ok ? '✓' : ''}
        </span>
      ) : (
        <Link
          to="/accounts"
          search={
            a.status === 'needs_reauth'
              ? { link: a.store }
              : a.store === 'steam' && a.statusCode === 'private_profile'
                ? { fix: a.id }
                : {}
          }
          className="fix"
          onClick={onNavigate}
        >
          {a.status === 'needs_reauth' ? t('accounts.connect') : t('accounts.fix')}
        </Link>
      )}
    </li>
  )
}
