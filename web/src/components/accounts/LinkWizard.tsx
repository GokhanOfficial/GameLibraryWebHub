import { Check, ExternalLink } from 'lucide-react'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useCompleteLink, useStartLink } from '@/api/accounts'
import { ApiError } from '@/api/client'
import type { LinkStart, Store, StoreAccount } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { linkMessage } from '@/lib/link-errors'
import { TextAreaField } from '@/components/ui/fields'
import { StoreGlyph } from '@/components/store/StoreGlyph'
import { MockAddressBar, MockEpicCode, MockPaste, MockSignIn, MockSteamRedirect } from './Illustrations'

type Step = 'intro' | 'open' | 'copy' | 'paste' | 'done'
const PASTE_STEPS: Step[] = ['open', 'copy', 'paste']

/** Known paste hints; anything else falls back to the store's own default. */
const DEFAULT_HINT: Record<Store, string> = {
  steam: '',
  epic: 'epic.authorization_code',
  gog: 'gog.redirect_url',
  amazon: 'amazon.redirect_url',
}
const KNOWN_HINTS = ['epic.authorization_code', 'gog.redirect_url', 'amazon.redirect_url']

type Props = { store: Store; onClose: () => void }

/**
 * Guided link flow in a dialog. Steam redirects away after an explanation;
 * Epic, GOG and Amazon walk through sign-in, copy and paste (D11, D12).
 */
export function LinkWizard({ store, onClose }: Props) {
  const { t } = useTranslation()
  const start = useStartLink()
  const complete = useCompleteLink()
  const [flow, setFlow] = useState<LinkStart | null>(null)
  const [step, setStep] = useState<Step>('intro')
  const [input, setInput] = useState('')
  const [linked, setLinked] = useState<StoreAccount | null>(null)
  const [opened, setOpened] = useState(false)
  const headingRef = useRef<HTMLHeadingElement>(null)
  const movedFocus = useRef(false)

  const storeName = t(`store.${store}.name`)
  const hintKey = flow?.pasteHint && KNOWN_HINTS.includes(flow.pasteHint) ? flow.pasteHint : DEFAULT_HINT[store]
  const expired = complete.error instanceof ApiError && complete.error.code === 'link_expired'

  // Keep keyboard and screen-reader users oriented when the step changes.
  useEffect(() => {
    if (!movedFocus.current) {
      movedFocus.current = true
      return
    }
    headingRef.current?.focus()
  }, [step])

  const begin = () => {
    start.mutate(store, {
      onSuccess: (data) => {
        if (data.mode === 'redirect') {
          window.location.assign(data.url)
          return
        }
        setFlow(data)
        setOpened(false)
        setInput('')
        complete.reset()
        setStep('open')
      },
    })
  }

  const restart = () => {
    complete.reset()
    setFlow(null)
    setStep('intro')
  }

  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (!flow || !input.trim()) return
    complete.mutate(
      { store, flowId: flow.flowId, input: input.trim() },
      {
        onSuccess: (account) => {
          setLinked(account)
          setStep('done')
        },
      },
    )
  }

  const pasteIndex = PASTE_STEPS.indexOf(step)
  const busy = start.isPending || complete.isPending

  return (
    <Dialog open onOpenChange={(open) => !open && !busy && onClose()}>
      <DialogContent
        size="md"
        locked={busy}
        title={t('accounts.link.title', { store: storeName })}
        description={pasteIndex >= 0 ? t('accounts.link.stepOf', { n: pasteIndex + 1, total: PASTE_STEPS.length }) : undefined}
      >
        <div className="wiz">
          {pasteIndex >= 0 && (
            <ol className="wiz-dots" aria-hidden="true">
              {PASTE_STEPS.map((s, i) => (
                <li key={s} className={i <= pasteIndex ? 'on' : ''} />
              ))}
            </ol>
          )}

          {step === 'intro' && (
            <>
              <h3 ref={headingRef} tabIndex={-1} className="wiz-h">
                {t(`accounts.link.intro.${store}.title`)}
              </h3>
              {store === 'steam' ? <MockSteamRedirect /> : <MockSignIn store={store} />}
              <p>{t(`accounts.link.intro.${store}.body`)}</p>
              <ul className="wiz-points">
                <li>{t('accounts.link.intro.noPassword', { store: storeName })}</li>
                <li>{t(`accounts.link.intro.${store}.point`)}</li>
              </ul>
              {start.error && <LinkError error={start.error} store={store} />}
              <div className="dlg-foot">
                <Button variant="outline" onClick={onClose} disabled={busy}>
                  {t('common.cancel')}
                </Button>
                <Button onClick={begin} disabled={busy}>
                  {start.isPending
                    ? t('common.working')
                    : store === 'steam'
                      ? t('accounts.link.toSteam')
                      : t('accounts.link.begin')}
                </Button>
              </div>
            </>
          )}

          {step === 'open' && flow && (
            <>
              <h3 ref={headingRef} tabIndex={-1} className="wiz-h">
                {t('accounts.link.open.title', { store: storeName })}
              </h3>
              <MockSignIn store={store} />
              <p>{t('accounts.link.open.body', { store: storeName })}</p>
              <p>
                <Button asChild>
                  <a href={flow.url} target="_blank" rel="noopener noreferrer" onClick={() => setOpened(true)}>
                    <StoreGlyph store={store} size={16} decorative />
                    {t('accounts.link.open.button', { store: storeName })}
                    <ExternalLink size={15} strokeWidth={2.2} aria-hidden="true" />
                    <span className="sr-only-v">{t('accounts.link.newTab')}</span>
                  </a>
                </Button>
              </p>
              <p className="wiz-tip">{t('accounts.link.open.tip')}</p>
              <WizardNav onBack={restart} backLabel={t('common.cancel')} onNext={() => setStep('copy')} nextLabel={opened ? t('accounts.link.open.next') : t('accounts.link.open.nextSkip')} />
            </>
          )}

          {step === 'copy' && (
            <>
              <h3 ref={headingRef} tabIndex={-1} className="wiz-h">
                {t(`accounts.link.hint.${hintKey}.copyTitle`)}
              </h3>
              {store === 'epic' ? <MockEpicCode /> : <MockAddressBar store={store === 'gog' ? 'gog' : 'amazon'} />}
              <p>{t(`accounts.link.hint.${hintKey}.copyBody`)}</p>
              <p className="wiz-tip">{t(`accounts.link.hint.${hintKey}.copyTip`)}</p>
              <WizardNav onBack={() => setStep('open')} onNext={() => setStep('paste')} nextLabel={t('accounts.link.copy.next')} />
            </>
          )}

          {step === 'paste' && flow && (
            <form onSubmit={submit} className="wiz-form" noValidate>
              <h3 ref={headingRef} tabIndex={-1} className="wiz-h">
                {t(`accounts.link.hint.${hintKey}.pasteTitle`)}
              </h3>
              <MockPaste store={store} />
              <TextAreaField
                label={t(`accounts.link.hint.${hintKey}.pasteLabel`)}
                hint={t(`accounts.link.hint.${hintKey}.pasteHint`)}
                value={input}
                onChange={setInput}
                rows={4}
                autoFocus
                disabled={complete.isPending}
                error={complete.error && !expired ? linkMessage(t, complete.error, store, hintKey) : null}
              />
              {expired && (
                <p className="auth-error" role="alert">
                  {t('accounts.link.errors.link_expired')}{' '}
                  <button type="button" className="linklike" onClick={restart}>
                    {t('accounts.link.startOver')}
                  </button>
                </p>
              )}
              <div className="dlg-foot">
                <Button type="button" variant="outline" onClick={() => setStep('copy')} disabled={complete.isPending}>
                  {t('common.back')}
                </Button>
                <Button type="submit" disabled={complete.isPending || !input.trim()}>
                  {complete.isPending ? t('accounts.link.linking') : t('accounts.link.submit')}
                </Button>
              </div>
            </form>
          )}

          {step === 'done' && (
            <>
              <div className="wiz-done">
                <span className="wiz-check" aria-hidden="true">
                  <Check size={26} strokeWidth={3} />
                </span>
                <h3 ref={headingRef} tabIndex={-1} className="wiz-h">
                  {t('accounts.link.done.title', { name: linked?.displayName ?? storeName })}
                </h3>
                <p>{t('accounts.link.done.body')}</p>
              </div>
              <div className="dlg-foot">
                <Button onClick={onClose}>{t('common.done')}</Button>
              </div>
            </>
          )}
        </div>
      </DialogContent>
    </Dialog>
  )
}

function WizardNav({
  onBack,
  backLabel,
  onNext,
  nextLabel,
}: {
  onBack: () => void
  backLabel?: string
  onNext: () => void
  nextLabel: string
}) {
  const { t } = useTranslation()
  return (
    <div className="dlg-foot">
      <Button variant="outline" onClick={onBack}>
        {backLabel ?? t('common.back')}
      </Button>
      <Button onClick={onNext}>{nextLabel}</Button>
    </div>
  )
}

function LinkError({ error, store }: { error: unknown; store: Store }) {
  const { t } = useTranslation()
  return (
    <p className="auth-error" role="alert">
      {linkMessage(t, error, store)}
    </p>
  )
}

