import { useNavigate } from '@tanstack/react-router'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useLogin } from '@/api/queries'
import { AuthCard, Field, FormError } from '@/components/auth/AuthCard'
import { Button } from '@/components/ui/button'

export function LoginPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const login = useLogin()
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')

  const submit = (e: FormEvent) => {
    e.preventDefault()
    login.mutate(
      { username: username.trim(), password },
      { onSuccess: () => void navigate({ to: '/', replace: true }) },
    )
  }

  return (
    <AuthCard title={t('login.title')} lead={t('login.lead')}>
      <form className="auth-form" onSubmit={submit}>
        <Field label={t('auth.username')} value={username} onChange={setUsername} autoComplete="username" autoFocus required />
        <Field label={t('auth.password')} type="password" value={password} onChange={setPassword} autoComplete="current-password" required />
        <FormError error={login.error} />
        <Button type="submit" size="lg" disabled={login.isPending}>
          {login.isPending ? t('login.submitting') : t('login.submit')}
        </Button>
      </form>
    </AuthCard>
  )
}
