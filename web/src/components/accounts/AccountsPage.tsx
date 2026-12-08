import { useNavigate, useSearch } from '@tanstack/react-router'
import { Plus, X } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useSyncAccount, useUnlinkAccount } from '@/api/accounts'
import { useAccounts } from '@/api/queries'
import { STORES, type Store, type StoreAccount } from '@/api/types'
import { Notice, Page, Section } from '@/components/page/Page'
import { StoreGlyph } from '@/components/store/StoreGlyph'
import { Button } from '@/components/ui/button'
import { ConfirmDialog } from '@/components/ui/confirm-dialog'
import { useToast } from '@/components/ui/toast'
import { useNow } from '@/hooks/use-now'
import { syncErrorText } from '@/lib/errors'
import { linkCodeMessage } from '@/lib/link-errors'
import type { AccountsSearch } from '@/lib/search'
import { AccountRow } from './AccountRow'
import { LinkWizard } from './LinkWizard'
import { SteamHelp } from './SteamHelp'

type Banner = { kind: 'ok' | 'error'; store: Store; code?: string }

/** `/accounts`: every linked store account, link wizard and fixes. */
export function AccountsPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const search = useSearch({ strict: false }) as AccountsSearch
  const toast = useToast()
  const query = useAccounts()
  const sync = useSyncAccount()
  const unlink = useUnlinkAccount()
  const [unlinking, setUnlinking] = useState<StoreAccount | null>(null)

  // The return from Steam's OpenID arrives as ?linked=steam or ?error=<code>. Show it, then tidy the URL.
  const [banner, setBanner] = useState<Banner | null>(() =>
    search.linked
      ? { kind: 'ok', store: search.linked }
      : search.error
        ? { kind: 'error', store: 'steam', code: search.error }
        : null,
  )
  useEffect(() => {
    if (search.linked || search.error) {
      void navigate({ to: '/accounts', search: { link: search.link, fix: search.fix }, replace: true, resetScroll: false })
    }
  }, [search.linked, search.error, search.link, search.fix, navigate])

  const accounts = query.data ?? []
  const now = useNow(accounts.map((a) => a.manualSyncAvailableAt))

  const setParams = (next: Pick<AccountsSearch, 'link' | 'fix'>) =>
    void navigate({ to: '/accounts', search: next, replace: false, resetScroll: false })
  const closeDialogs = () => void navigate({ to: '/accounts', search: {}, replace: true, resetScroll: false })

  const fixAccount = search.fix ? accounts.find((a) => a.id === search.fix && a.store === 'steam') : undefined

  return (
    <Page title={t('accounts.page.title')} lead={t('accounts.page.lead')}>
      {banner && (
        <div className={banner.kind === 'ok' ? 'banner ok' : 'banner error'} role={banner.kind === 'ok' ? 'status' : 'alert'}>
          <span>
            {banner.kind === 'ok'
              ? t('accounts.link.returned.ok', { store: t(`store.${banner.store}.name`) })
              : linkCodeMessage(t, banner.code ?? 'unknown', banner.store)}
          </span>
          <button type="button" className="tx" aria-label={t('common.dismiss')} onClick={() => setBanner(null)}>
            <X size={16} strokeWidth={2.2} aria-hidden="true" />
          </button>
        </div>
      )}

      {query.isError && (
        <Notice role="alert">
          {t('accounts.page.error')}{' '}
          <button type="button" className="linklike" onClick={() => void query.refetch()}>
            {t('common.retry')}
          </button>
        </Notice>
      )}

      {STORES.map((store) => {
        const list = accounts.filter((a) => a.store === store)
        return (
          <Section
            key={store}
            title={t(`store.${store}.name`)}
            lead={t(`accounts.storeHint.${store}`)}
            actions={
              <Button size="sm" variant={list.length ? 'outline' : 'default'} onClick={() => setParams({ link: store })}>
                <Plus size={15} strokeWidth={2.4} aria-hidden="true" />
                {list.length ? t('accounts.linkAnother') : t('accounts.connect')}
                <span className="sr-only-v"> {t(`store.${store}.name`)}</span>
              </Button>
            }
          >
            {query.isPending ? (
              <Notice role="status">{t('accounts.loading')}</Notice>
            ) : list.length === 0 ? (
              <div className="store-empty">
                <StoreGlyph store={store} size={18} decorative />
                <span>{t('accounts.notLinked', { store: t(`store.${store}.name`) })}</span>
              </div>
            ) : (
              <ul className="acct-list">
                {list.map((a) => (
                  <AccountRow
                    key={a.id}
                    account={a}
                    now={now}
                    onSync={() =>
                      sync.mutate(a.id, {
                        onSuccess: () => toast(t('accounts.syncStarted')),
                        onError: (err) => toast(syncErrorText(t, err), 'error'),
                      })
                    }
                    onReconnect={() => setParams({ link: a.store })}
                    onSteamHelp={() => setParams({ fix: a.id })}
                    onUnlink={() => {
                      unlink.reset()
                      setUnlinking(a)
                    }}
                  />
                ))}
              </ul>
            )}
          </Section>
        )
      })}

      {search.link && <LinkWizard key={search.link} store={search.link} onClose={closeDialogs} />}
      {fixAccount && <SteamHelp key={fixAccount.id} account={fixAccount} onClose={closeDialogs} />}

      <ConfirmDialog
        open={unlinking !== null}
        onOpenChange={(open) => !open && setUnlinking(null)}
        danger
        title={t('accounts.unlinkConfirm.title', { name: unlinking?.displayName ?? '' })}
        description={t('accounts.unlinkConfirm.body', { store: unlinking ? t(`store.${unlinking.store}.name`) : '' })}
        confirmLabel={t('accounts.unlink')}
        pending={unlink.isPending}
        error={unlink.error}
        onConfirm={() =>
          unlinking &&
          unlink.mutate(unlinking.id, {
            onSuccess: () => {
              toast(t('accounts.unlinked', { name: unlinking.displayName }))
              setUnlinking(null)
            },
          })
        }
      />
    </Page>
  )
}
