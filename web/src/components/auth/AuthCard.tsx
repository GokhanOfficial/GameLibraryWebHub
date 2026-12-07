import { useId } from 'react'
import { useTranslation } from 'react-i18next'
import { ApiError } from '@/api/client'
import { Mark } from '@/components/brand/Mark'

type CardProps = { title: string; lead?: string; children: React.ReactNode }

/** Centered Vitrin card used by setup, login and invite pages. */
export function AuthCard({ title, lead, children }: CardProps) {
  return (
    <main className="auth">
      <section className="auth-card" aria-labelledby="auth-title">
        <div className="auth-brand">
          <Mark size={40} />
          GeekGameLibrary
        </div>
        <div>
          <h1 id="auth-title">{title}</h1>
          {lead && <p className="lead">{lead}</p>}
        </div>
        {children}
      </section>
    </main>
  )
}

type FieldProps = {
  label: string
  hint?: string
  type?: 'text' | 'password'
  value: string
  onChange: (v: string) => void
  autoComplete: string
  autoFocus?: boolean
  required?: boolean
}

export function Field({ label, hint, type = 'text', value, onChange, ...rest }: FieldProps) {
  const id = useId()
  return (
    <div className="field">
      <label htmlFor={id}>{label}</label>
      <input
        id={id}
        type={type}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        aria-describedby={hint ? `${id}-hint` : undefined}
        spellCheck={false}
        {...rest}
      />
      {hint && <small id={`${id}-hint`}>{hint}</small>}
    </div>
  )
}

/** Translated form error: known API codes get local copy, otherwise the server message. */
export function FormError({ error }: { error: unknown }) {
  const { t } = useTranslation()
  if (!error) return null
  const message =
    error instanceof ApiError
      ? t(`errors.${error.code}`, { defaultValue: error.message || t('errors.unknown') })
      : t('errors.network')
  return (
    <p className="auth-error" role="alert">
      {message}
    </p>
  )
}
