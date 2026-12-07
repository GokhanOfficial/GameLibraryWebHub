import { useNavigate } from '@tanstack/react-router'
import { useQuery } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { setupStatusQuery, useLogin } from '@/api/queries'
import { AuthCard, Field, FormError } from '@/components/auth/AuthCard'
import { Button } from '@/components/ui/button'

const OIDC_ERROR_KEYS: Record<string, string> = {
  provider_error: 'errors.oidc_provider_error',
  provider_unavailable: 'errors.oidc_provider_unavailable',
  callback_failed: 'errors.oidc_callback_failed',
  account_disabled: 'errors.oidc_account_disabled',
  registration_disabled: 'errors.oidc_registration_disabled',
}

function readOidcError(): string | null {
  try {
    return new URLSearchParams(window.location.search).get('oidc_error')
  } catch {
    return null
  }
}

export function LoginPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const login = useLogin()
  const status = useQuery(setupStatusQuery)
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')

  const oidc = status.data?.oidc
  const oidcEnabled = oidc?.enabled ?? false
  const localDisabled = oidcEnabled && (oidc?.disableLocalLogin ?? false)
  const oidcError = readOidcError()
  const oidcErrorText = oidcError ? t(OIDC_ERROR_KEYS[oidcError] ?? 'errors.oidc_callback_failed') : null

  const submit = (e: FormEvent) => {
    e.preventDefault()
    login.mutate(
      { username: username.trim(), password },
      { onSuccess: () => void navigate({ to: '/', replace: true }) },
    )
  }

  return (
    <AuthCard title={t('login.title')} lead={t('login.lead')}>
      {oidcErrorText && (
        <p className="auth-error" role="alert">
          {oidcErrorText}
        </p>
      )}
      {oidcEnabled && (
        <div className="auth-oidc">
          <Button asChild size="lg">
            <a href="/api/v1/auth/oidc/login">
              {t('login.oidcSubmit', { provider: oidc?.providerName || 'SSO' })}
            </a>
          </Button>
        </div>
      )}
      {oidcEnabled && !localDisabled && (
        <div className="auth-divider" aria-hidden="true">
          <span>{t('auth.or')}</span>
        </div>
      )}
      {!localDisabled && (
        <form className="auth-form" onSubmit={submit}>
          <Field label={t('auth.username')} value={username} onChange={setUsername} autoComplete="username" autoFocus={!oidcEnabled} required />
          <Field label={t('auth.password')} type="password" value={password} onChange={setPassword} autoComplete="current-password" required />
          <FormError error={login.error} />
          <Button type="submit" size="lg" variant={oidcEnabled ? 'outline' : 'default'} disabled={login.isPending}>
            {login.isPending ? t('login.submitting') : t('login.submit')}
          </Button>
        </form>
      )}
    </AuthCard>
  )
}
