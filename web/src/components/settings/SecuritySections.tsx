import { Monitor, Smartphone } from 'lucide-react'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from '@tanstack/react-router'
import { ApiError } from '@/api/client'
import { useLogout } from '@/api/queries'
import { useChangePassword, useRevokeSession, useSessions } from '@/api/profile'
import type { SessionInfo } from '@/api/types'
import { Notice, Section } from '@/components/page/Page'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/fields'
import { useToast } from '@/components/ui/toast'
import { errorText } from '@/lib/errors'
import { formatAgo, formatDateTime } from '@/lib/format'
import { describeUserAgent } from '@/lib/user-agent'

const MIN_PASSWORD = 10

export function PasswordSection() {
  const { t } = useTranslation()
  const toast = useToast()
  const change = useChangePassword()
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [confirm, setConfirm] = useState('')
  const [errors, setErrors] = useState<{ next?: string; confirm?: string }>({})

  const submit = (e: FormEvent) => {
    e.preventDefault()
    const found: typeof errors = {}
    if (next.length < MIN_PASSWORD) found.next = t('errors.password_too_short')
    else if (confirm !== next) found.confirm = t('settings.password.mismatch')
    setErrors(found)
    if (found.next || found.confirm) return
    change.mutate(
      { currentPassword: current, newPassword: next },
      {
        onSuccess: () => {
          setCurrent('')
          setNext('')
          setConfirm('')
          toast(t('settings.password.changed'))
        },
      },
    )
  }

  const currentError = change.error instanceof ApiError && change.error.code === 'current_password_invalid'
  return (
    <Section title={t('settings.password.title')} lead={t('settings.password.lead')}>
      <form className="form-stack narrow" onSubmit={submit} noValidate>
        <Field
          label={t('settings.password.current')}
          type="password"
          value={current}
          onChange={setCurrent}
          autoComplete="current-password"
          required
          error={currentError ? errorText(t, change.error) : null}
        />
        <Field
          label={t('settings.password.new')}
          type="password"
          value={next}
          onChange={(v) => {
            setNext(v)
            setErrors({})
          }}
          autoComplete="new-password"
          required
          hint={t('settings.password.hint', { count: MIN_PASSWORD })}
          error={errors.next ?? null}
        />
        <Field
          label={t('settings.password.confirm')}
          type="password"
          value={confirm}
          onChange={(v) => {
            setConfirm(v)
            setErrors({})
          }}
          autoComplete="new-password"
          required
          error={errors.confirm ?? null}
        />
        {change.error && !currentError && (
          <p className="auth-error" role="alert">
            {errorText(t, change.error)}
          </p>
        )}
        <div className="form-foot">
          <Button type="submit" disabled={change.isPending || !current || !next || !confirm}>
            {change.isPending ? t('common.saving') : t('settings.password.submit')}
          </Button>
        </div>
      </form>
    </Section>
  )
}

export function SessionsSection() {
  const { t, i18n } = useTranslation()
  const locale = i18n.resolvedLanguage ?? 'en'
  const toast = useToast()
  const navigate = useNavigate()
  const sessions = useSessions()
  const revoke = useRevokeSession()
  const logout = useLogout()
  const [revokingId, setRevokingId] = useState<number | null>(null)

  const label = (s: SessionInfo) => {
    const d = describeUserAgent(s.userAgent)
    if (!d) return t('settings.sessions.unknownDevice')
    return d.browser && d.os ? t('settings.sessions.browserOn', { browser: d.browser, os: d.os }) : d.browser || d.os
  }

  const list = [...(sessions.data ?? [])].sort((a, b) => Number(b.current) - Number(a.current) || b.lastSeenAt.localeCompare(a.lastSeenAt))

  return (
    <Section title={t('settings.sessions.title')} lead={t('settings.sessions.lead')}>
      {sessions.isPending ? (
        <Notice role="status">{t('common.loading')}</Notice>
      ) : sessions.isError ? (
        <Notice role="alert">{t('settings.sessions.error')}</Notice>
      ) : (
        <ul className="rows">
          {list.map((s) => {
            const mobile = /Android|iPhone|iPad/.test(s.userAgent)
            const Icon = mobile ? Smartphone : Monitor
            return (
              <li key={s.id} className="row-item">
                <span className="gl" aria-hidden="true">
                  <Icon size={18} strokeWidth={1.9} />
                </span>
                <div className="row-main">
                  <div className="row-title">
                    <b>{label(s)}</b>
                    {s.current && <Badge tone="ok">{t('settings.sessions.current')}</Badge>}
                  </div>
                  <p className="row-sub">
                    <span title={formatDateTime(s.lastSeenAt, locale)}>
                      {t('settings.sessions.lastSeen', { when: formatAgo(s.lastSeenAt, t, locale) })}
                    </span>
                    <span aria-hidden="true"> · </span>
                    {t('settings.sessions.signedIn', { date: formatDateTime(s.createdAt, locale) })}
                  </p>
                </div>
                {s.current ? (
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => logout.mutate(undefined, { onSettled: () => void navigate({ to: '/login' }) })}
                  >
                    {t('user.logout')}
                  </Button>
                ) : (
                  <Button
                    size="sm"
                    variant="danger-outline"
                    disabled={revoke.isPending && revokingId === s.id}
                    onClick={() => {
                      setRevokingId(s.id)
                      revoke.mutate(s.id, {
                        onSuccess: () => toast(t('settings.sessions.revoked')),
                        onError: (err) => toast(errorText(t, err), 'error'),
                      })
                    }}
                  >
                    {t('settings.sessions.revoke')}
                    <span className="sr-only-v"> {label(s)}</span>
                  </Button>
                )}
              </li>
            )
          })}
        </ul>
      )}
    </Section>
  )
}
