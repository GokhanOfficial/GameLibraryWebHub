import { KeyRound, RefreshCw, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import type { AccountStatus, StoreAccount } from '@/api/types'
import { StoreGlyph } from '@/components/store/StoreGlyph'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { accountProblem } from '@/lib/accounts'
import { formatAgo, formatCountdown, formatDateTime } from '@/lib/format'

const TONE: Record<AccountStatus, 'ok' | 'warn' | 'danger'> = {
  ok: 'ok',
  warning: 'warn',
  needs_reauth: 'warn',
  error: 'danger',
}

type Props = {
  account: StoreAccount
  /** Ticking clock for the sync cooldown countdown. */
  now: number
  onSync: () => void
  onReconnect: () => void
  onSteamHelp: () => void
  onUnlink: () => void
}

/** One linked store account: health, last sync, and the actions that make sense for its state. */
export function AccountRow({ account: a, now, onSync, onReconnect, onSteamHelp, onUnlink }: Props) {
  const { t, i18n } = useTranslation()
  const locale = i18n.resolvedLanguage ?? 'en'
  const problem = accountProblem(t, a)
  const cooldown = a.manualSyncAvailableAt ? Date.parse(a.manualSyncAvailableAt) - now : 0
  const cooling = cooldown > 0
  const privateProfile = a.statusCode === 'private_profile'
  const reauth = a.status === 'needs_reauth'
  const lastIso = a.lastSuccessAt ?? a.lastSyncAt

  return (
    <li className={a.status === 'ok' ? 'acct' : 'acct bad'}>
      <span className="gl">
        <StoreGlyph store={a.store} size={20} decorative />
      </span>
      <div className="acct-main">
        <div className="acct-name">
          <b>{a.displayName}</b>
          <Badge tone={a.syncing ? 'neutral' : TONE[a.status]}>
            {a.syncing ? t('accounts.syncingNow') : t(`accounts.badge.${a.status}`)}
          </Badge>
          {a.hasOwnApiKey && (
            <Badge tone="accent" title={t('accounts.steamHelp.key.isSet')}>
              <KeyRound size={11} strokeWidth={2.4} aria-hidden="true" />
              {t('accounts.ownKey')}
            </Badge>
          )}
        </div>
        <p className="acct-meta">
          <span title={a.lastSyncAt ? formatDateTime(a.lastSyncAt, locale) : undefined}>
            {lastIso ? t('accounts.synced', { when: formatAgo(lastIso, t, locale, now) }) : t('accounts.neverSynced')}
          </span>
          <span aria-hidden="true"> · </span>
          <span>{t('accounts.items', { count: a.itemCount })}</span>
        </p>
        {problem && (
          <p className="acct-problem">
            <b>{problem.title}</b>
            {problem.help && <> {problem.help}</>}
            {a.status === 'error' && a.lastError && (
              <span className="acct-detail">
                {' '}
                {t('accounts.detail')}: {a.lastError}
              </span>
            )}
          </p>
        )}
      </div>
      <div className="acct-acts">
        {reauth && (
          <Button size="sm" onClick={onReconnect}>
            {t('accounts.reconnect')}
          </Button>
        )}
        {a.store === 'steam' && (
          <Button size="sm" variant={privateProfile ? 'default' : 'ghost'} onClick={onSteamHelp}>
            {privateProfile ? t('accounts.fixPrivate') : t('accounts.steamHelp.open')}
          </Button>
        )}
        {!reauth && (
          <Button
            size="sm"
            variant="outline"
            disabled={a.syncing || cooling}
            onClick={onSync}
            className={a.syncing ? 'spin' : undefined}
          >
            <RefreshCw size={14} strokeWidth={2.2} aria-hidden="true" />
            {a.syncing ? t('accounts.syncing') : cooling ? t('accounts.syncIn', { time: formatCountdown(cooldown) }) : t('accounts.syncNow')}
          </Button>
        )}
        <Button size="sm" variant="danger-outline" onClick={onUnlink} aria-label={t('accounts.unlinkLabel', { name: a.displayName })}>
          <Trash2 size={14} strokeWidth={2.2} aria-hidden="true" />
          {t('accounts.unlink')}
        </Button>
      </div>
    </li>
  )
}
