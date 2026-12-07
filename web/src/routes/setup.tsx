import { useNavigate } from '@tanstack/react-router'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useSetup } from '@/api/queries'
import { AuthCard, Field, FormError } from '@/components/auth/AuthCard'
import { Button } from '@/components/ui/button'

/** First-run page: creates the instance admin. */
export function SetupPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const setup = useSetup()
  const [username, setUsername] = useState('')
  const [displayName, setDisplayName] = useState('')
  const [password, setPassword] = useState('')

  const submit = (e: FormEvent) => {
    e.preventDefault()
    setup.mutate(
      { username: username.trim(), displayName: displayName.trim() || username.trim(), password },
      { onSuccess: () => void navigate({ to: '/', replace: true }) },
    )
  }

  return (
    <AuthCard title={t('setup.title')} lead={t('setup.lead')}>
      <form className="auth-form" onSubmit={submit}>
        <Field label={t('auth.username')} value={username} onChange={setUsername} autoComplete="username" autoFocus required />
        <Field label={t('auth.displayName')} hint={t('auth.displayNameHint')} value={displayName} onChange={setDisplayName} autoComplete="name" />
        <Field label={t('auth.password')} type="password" value={password} onChange={setPassword} autoComplete="new-password" required />
        <FormError error={setup.error} />
        <Button type="submit" size="lg" disabled={setup.isPending}>
          {setup.isPending ? t('setup.creating') : t('setup.submit')}
        </Button>
      </form>
    </AuthCard>
  )
}
