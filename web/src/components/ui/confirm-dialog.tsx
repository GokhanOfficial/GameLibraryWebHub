import { AlertDialog as AlertPrimitive } from 'radix-ui'
import { useRef, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { FormError } from '@/components/auth/AuthCard'
import { Button } from './button'

type Props = {
  open: boolean
  onOpenChange: (open: boolean) => void
  title: string
  description: ReactNode
  confirmLabel: string
  /** Red button for destructive actions. */
  danger?: boolean
  /** When set, the user must type this exact text before the action enables. */
  phrase?: string
  pending?: boolean
  error?: unknown
  onConfirm: () => void
}

/** Confirmation for destructive actions. Cancel is focused first; typed phrase focuses its field. */
export function ConfirmDialog({ open, onOpenChange, ...body }: Props) {
  return (
    <AlertPrimitive.Root open={open} onOpenChange={(next) => (body.pending ? undefined : onOpenChange(next))}>
      <AlertPrimitive.Portal>
        <AlertPrimitive.Overlay className="dlg-overlay" />
        <ConfirmBody {...body} />
      </AlertPrimitive.Portal>
    </AlertPrimitive.Root>
  )
}

type BodyProps = Omit<Props, 'open' | 'onOpenChange'>

// Mounted only while open, so the typed phrase resets every time.
function ConfirmBody({ title, description, confirmLabel, danger, phrase, pending, error, onConfirm }: BodyProps) {
  const { t } = useTranslation()
  const [typed, setTyped] = useState('')
  const inputRef = useRef<HTMLInputElement>(null)
  const ready = !phrase || typed.trim() === phrase
  return (
    <AlertPrimitive.Content
      className="dlg dlg-sm"
      onOpenAutoFocus={
        phrase
          ? (e) => {
              e.preventDefault()
              inputRef.current?.focus()
            }
          : undefined
      }
    >
      <header className="dlg-head">
        <div>
          <AlertPrimitive.Title className="dlg-title">{title}</AlertPrimitive.Title>
        </div>
      </header>
      <div className="dlg-body">
        <AlertPrimitive.Description asChild>
          <div className="dlg-desc">{description}</div>
        </AlertPrimitive.Description>
        {phrase && (
          <div className="field">
            <label htmlFor="confirm-phrase">{t('confirm.typePhrase', { phrase })}</label>
            <input
              id="confirm-phrase"
              ref={inputRef}
              value={typed}
              onChange={(e) => setTyped(e.target.value)}
              autoComplete="off"
              autoCapitalize="off"
              spellCheck={false}
              onKeyDown={(e) => {
                if (e.key === 'Enter' && ready && !pending) {
                  e.preventDefault()
                  onConfirm()
                }
              }}
            />
          </div>
        )}
        <FormError error={error} />
        <div className="dlg-foot">
          <AlertPrimitive.Cancel asChild>
            <Button variant="outline" disabled={pending}>
              {t('common.cancel')}
            </Button>
          </AlertPrimitive.Cancel>
          <Button variant={danger ? 'danger' : 'default'} disabled={!ready || pending} onClick={onConfirm}>
            {pending ? t('common.working') : confirmLabel}
          </Button>
        </div>
      </div>
    </AlertPrimitive.Content>
  )
}
