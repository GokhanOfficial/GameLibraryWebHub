import { useNavigate } from '@tanstack/react-router'
import { useQuery } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { setupStatusQuery, useSetup } from '@/api/queries'
import { AuthCard, Field, FormError } from '@/components/auth/AuthCard'
import { Button } from '@/components/ui/button'

/** First-run page: creates the instance admin. */
export function SetupPage() {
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
      <form className="auth-form" onSubmit={submit}>
        <Field label={t('auth.username')} value={username} onChange={setUsername} autoComplete="username" autoFocus required />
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
        <Button type="submit" size="lg" disabled={setup.isPending}>
          {setup.isPending ? t('setup.creating') : t('setup.submit')}
        </Button>
      </form>
    </AuthCard>
  )
}
