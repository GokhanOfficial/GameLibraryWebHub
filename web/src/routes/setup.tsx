import { useNavigate } from '@tanstack/react-router'
import { useQuery } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { oidcPendingQuery, setupStatusQuery, useCompleteOidcSetup, useSetup } from '@/api/queries'
import { AuthCard, Field, FormError } from '@/components/auth/AuthCard'
import { Button } from '@/components/ui/button'

const OIDC_ERROR_KEYS: Record<string, string> = {
  provider_error: 'errors.oidc_provider_error',
  provider_unavailable: 'errors.oidc_provider_unavailable',
  callback_failed: 'errors.oidc_callback_failed',
  account_disabled: 'errors.oidc_account_disabled',
  registration_disabled: 'errors.oidc_registration_disabled',
}

function readSearchParam(name: string): string | null {
  try {
    return new URLSearchParams(window.location.search).get(name)
  } catch {
    return null
  }
}

/** First-run page: creates the instance admin (local or via OIDC). */
export function SetupPage() {
  const isOidcPending = readSearchParam('oidc') === '1'
  if (isOidcPending) {
    return <OidcSetupComplete />
  }
  return <StandardSetup />
}

function OidcSetupComplete() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const pending = useQuery(oidcPendingQuery)
  const complete = useCompleteOidcSetup()
  const [setupToken, setSetupToken] = useState('')
  const [username, setUsername] = useState<string | null>(null)
  const [displayName, setDisplayName] = useState<string | null>(null)

  if (pending.isPending) {
    return (
      <AuthCard title={t('setup.oidcTitle')} lead={t('setup.oidcLead')}>
        <div className="skeleton" style={{ height: 46, borderRadius: 99 }} role="status" aria-label={t('common.loading')} />
      </AuthCard>
    )
  }

  if (pending.isError || !pending.data) {
    return (
      <AuthCard title={t('setup.oidcTitle')} lead={t('errors.oidc_setup_expired')}>
        <div className="auth-oidc">
          <Button asChild size="lg">
            <a href="/api/v1/auth/oidc/login">{t('setup.oidcRetry')}</a>
          </Button>
        </div>
      </AuthCard>
    )
  }

  const effectiveUsername = username ?? pending.data.username
  const effectiveDisplayName = displayName ?? pending.data.displayName

  const submit = (e: FormEvent) => {
    e.preventDefault()
    complete.mutate(
      {
        setupToken: setupToken.trim(),
        username: effectiveUsername.trim(),
        displayName: effectiveDisplayName.trim() || effectiveUsername.trim(),
      },
      { onSuccess: () => void navigate({ to: '/', replace: true }) },
    )
  }

  return (
    <AuthCard title={t('setup.oidcTitle')} lead={t('setup.oidcLead')}>
      <div className="auth-oidc-badge">
        <strong>{pending.data.displayName}</strong>
        <span>{pending.data.providerName}</span>
      </div>
      <form className="auth-form" onSubmit={submit}>
        <Field label={t('auth.username')} value={effectiveUsername} onChange={setUsername} autoComplete="username" required />
        <Field label={t('auth.displayName')} hint={t('auth.displayNameHint')} value={effectiveDisplayName} onChange={setDisplayName} autoComplete="name" />
        <Field
          label={t('setup.token')}
          hint={t('setup.tokenHint')}
          value={setupToken}
          onChange={setSetupToken}
          autoComplete="off"
          autoFocus
          required
        />
        <FormError error={complete.error} />
        <Button type="submit" size="lg" disabled={complete.isPending}>
          {complete.isPending ? t('setup.creating') : t('setup.oidcConfirm')}
        </Button>
      </form>
    </AuthCard>
  )
}

function StandardSetup() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const setup = useSetup()
  const status = useQuery(setupStatusQuery)
  const [username, setUsername] = useState('')
  const [displayName, setDisplayName] = useState('')
  const [password, setPassword] = useState('')
  const [setupToken, setSetupToken] = useState('')
  // Only asked for when the operator set GGL_SETUP_TOKEN on the server.
  const tokenRequired = status.data?.setupTokenRequired ?? false
  const oidc = status.data?.oidc
  const oidcEnabled = oidc?.enabled ?? false
  const localDisabled = oidcEnabled && (oidc?.disableLocalLogin ?? false)
  const oidcError = readSearchParam('oidc_error')
  const oidcErrorText = oidcError ? t(OIDC_ERROR_KEYS[oidcError] ?? 'errors.oidc_callback_failed') : null

  const submit = (e: FormEvent) => {
    e.preventDefault()
    setup.mutate(
      {
        username: username.trim(),
        displayName: displayName.trim() || username.trim(),
        password,
        ...(tokenRequired ? { setupToken: setupToken.trim() } : {}),
      },
      { onSuccess: () => void navigate({ to: '/', replace: true }) },
    )
  }

  return (
    <AuthCard title={t('setup.title')} lead={t('setup.lead')}>
      {oidcErrorText && (
        <p className="auth-error" role="alert">
          {oidcErrorText}
        </p>
      )}
      {oidcEnabled && (
        <div className="auth-oidc">
          <Button asChild size="lg">
            <a href="/api/v1/auth/oidc/login">
              {t('setup.oidcSubmit', { provider: oidc?.providerName || 'SSO' })}
            </a>
          </Button>
          {tokenRequired && <p className="auth-oidc-hint">{t('setup.oidcTokenHint')}</p>}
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
          <Field label={t('auth.displayName')} hint={t('auth.displayNameHint')} value={displayName} onChange={setDisplayName} autoComplete="name" />
          <Field label={t('auth.password')} type="password" value={password} onChange={setPassword} autoComplete="new-password" required />
          {tokenRequired && (
            <Field
              label={t('setup.token')}
              hint={t('setup.tokenHint')}
              value={setupToken}
              onChange={setSetupToken}
              autoComplete="off"
              required
            />
          )}
          <FormError error={setup.error} />
          <Button type="submit" size="lg" variant={oidcEnabled ? 'outline' : 'default'} disabled={setup.isPending}>
            {setup.isPending ? t('setup.creating') : t('setup.submit')}
          </Button>
        </form>
      )}
    </AuthCard>
  )
}
