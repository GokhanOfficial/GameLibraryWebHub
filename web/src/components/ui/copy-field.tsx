import { Check, Copy } from 'lucide-react'
import { useId, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button } from './button'

type Props = { label: string; value: string }

/** Read-only value with a copy button. The text is selected on focus as a fallback when the clipboard API is blocked. */
export function CopyField({ label, value }: Props) {
  const { t } = useTranslation()
  const id = useId()
  const inputRef = useRef<HTMLInputElement>(null)
  const [copied, setCopied] = useState(false)

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(value)
      setCopied(true)
      window.setTimeout(() => setCopied(false), 2200)
    } catch {
      inputRef.current?.focus()
      inputRef.current?.select()
    }
  }

  return (
    <div className="field copy">
      <label htmlFor={id}>{label}</label>
      <div className="copy-row">
        <input id={id} ref={inputRef} value={value} readOnly onFocus={(e) => e.currentTarget.select()} spellCheck={false} />
        <Button type="button" onClick={() => void copy()}>
          {copied ? <Check size={16} strokeWidth={2.6} aria-hidden="true" /> : <Copy size={16} strokeWidth={2} aria-hidden="true" />}
          {copied ? t('common.copied') : t('common.copy')}
        </Button>
      </div>
      <span className="sr-only-v" role="status">
        {copied ? t('common.copied') : ''}
      </span>
    </div>
  )
}
