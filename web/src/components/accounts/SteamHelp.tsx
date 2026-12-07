import { ExternalLink, KeyRound } from 'lucide-react'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useRemoveSteamApiKey, useSetSteamApiKey, useSyncAccount } from '@/api/accounts'
import type { StoreAccount } from '@/api/types'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Field } from '@/components/ui/fields'
import { useToast } from '@/components/ui/toast'
import { errorText, syncErrorText } from '@/lib/errors'
import { MockSteamPrivacy } from './Illustrations'

const KEY_URL = 'https://steamcommunity.com/dev/apikey'
const KEY_FORMAT = /^[0-9a-fA-F]{32}$/

type Props = { account: StoreAccount; onClose: () => void }

/** Fixes for a private Steam library: make game details public, or use the account's own Web API key (D11). */
export function SteamHelp({ account, onClose }: Props) {
  const { t } = useTranslation()
  const toast = useToast()
  const save = useSetSteamApiKey(account.id)
  const remove = useRemoveSteamApiKey(account.id)
  const sync = useSyncAccount()
  const [apiKey, setApiKey] = useState('')
  const [formatError, setFormatError] = useState<string | null>(null)
  const privateProfile = account.statusCode === 'private_profile'

  const submit = (e: FormEvent) => {
    e.preventDefault()
    const value = apiKey.trim()
    if (!KEY_FORMAT.test(value)) {
      setFormatError(t('accounts.steamHelp.key.format'))
      return
    }
    setFormatError(null)
    save.mutate(value, {
      onSuccess: () => {
        setApiKey('')
        toast(t('accounts.steamHelp.key.saved'))
      },
    })
  }

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent
        size="lg"
        title={t('accounts.steamHelp.title', { name: account.displayName })}
        description={privateProfile ? t('accounts.steamHelp.leadPrivate') : t('accounts.steamHelp.lead')}
      >
        <div className="help-grid">
          <section className="help-opt" aria-labelledby="steam-opt-public">
            <h3 id="steam-opt-public">
              <span className="num" aria-hidden="true">1</span>
              {t('accounts.steamHelp.public.title')}
            </h3>
            <MockSteamPrivacy />
            <ol className="steps">
              <li>{t('accounts.steamHelp.public.s1')}</li>
              <li>{t('accounts.steamHelp.public.s2')}</li>
              <li>{t('accounts.steamHelp.public.s3')}</li>
              <li>{t('accounts.steamHelp.public.s4')}</li>
            </ol>
            <Button
              variant="outline"
              size="sm"
              className="btn-start"
              disabled={account.syncing || sync.isPending}
              onClick={() =>
                sync.mutate(account.id, {
                  onSuccess: () => toast(t('accounts.syncStarted')),
                  onError: (err) => toast(syncErrorText(t, err), 'error'),
                })
              }
            >
              {t('accounts.steamHelp.public.syncAgain')}
            </Button>
          </section>

          <section className="help-opt" aria-labelledby="steam-opt-key">
            <h3 id="steam-opt-key">
              <span className="num" aria-hidden="true">2</span>
              {t('accounts.steamHelp.key.title')}
            </h3>
            <p>{t('accounts.steamHelp.key.body')}</p>
            {account.hasOwnApiKey ? (
              <div className="key-set">
                <Badge tone="ok">
                  <KeyRound size={12} strokeWidth={2.4} aria-hidden="true" />
                  {t('accounts.steamHelp.key.isSet')}
                </Badge>
                <Button
                  variant="danger-outline"
                  size="sm"
                  disabled={remove.isPending}
                  onClick={() =>
                    remove.mutate(undefined, {
                      onSuccess: () => toast(t('accounts.steamHelp.key.removed')),
                    })
                  }
                >
                  {remove.isPending ? t('common.working') : t('accounts.steamHelp.key.remove')}
                </Button>
                {remove.error && (
                  <p className="auth-error" role="alert">
                    {errorText(t, remove.error)}
                  </p>
                )}
              </div>
            ) : null}
            <form onSubmit={submit} className="key-form" noValidate>
              <Field
                label={account.hasOwnApiKey ? t('accounts.steamHelp.key.replaceLabel') : t('accounts.steamHelp.key.label')}
                type="password"
                value={apiKey}
                onChange={(v) => {
                  setApiKey(v)
                  setFormatError(null)
                }}
                autoComplete="off"
                maxLength={64}
                hint={t('accounts.steamHelp.key.hint')}
                error={formatError ?? (save.error ? errorText(t, save.error) : null)}
              />
              <div className="key-acts">
                <Button type="submit" size="sm" disabled={save.isPending || !apiKey.trim()}>
                  {save.isPending ? t('common.saving') : t('accounts.steamHelp.key.save')}
                </Button>
                <a className="textlink" href={KEY_URL} target="_blank" rel="noopener noreferrer">
                  {t('accounts.steamHelp.key.get')}
                  <ExternalLink size={13} strokeWidth={2.2} aria-hidden="true" />
                  <span className="sr-only-v">{t('accounts.link.newTab')}</span>
                </a>
              </div>
            </form>
          </section>
        </div>
        <div className="dlg-foot">
          <Button onClick={onClose}>{t('common.done')}</Button>
        </div>
      </DialogContent>
    </Dialog>
  )
}
