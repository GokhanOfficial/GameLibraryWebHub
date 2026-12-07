import { Link, useNavigate, useParams } from '@tanstack/react-router'
import { useQuery } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { inviteQuery, useAcceptInvite, useMe, useSignup } from '@/api/queries'
import { AuthCard, Field, FormError } from '@/components/auth/AuthCard'
import { Button } from '@/components/ui/button'

/** Route adapter: `/invite/$token`. */
export function InviteRoute() {
  const { token } = useParams({ strict: false })
  return token ? <InvitePage token={token} /> : null
}

/** Invite landing page: sign up (and join the group), or accept when already signed in. */
function InvitePage({ token }: { token: string }) {
  const { t } = useTranslation()
  const invite = useQuery(inviteQuery(token))
  const meQuery = useMe()
  const me = meQuery.data

  if (invite.isPending || meQuery.isPending) {
    return (
      <AuthCard title={t('invite.checking')}>
        <div className="skeleton" style={{ height: 46, borderRadius: 99 }} role="status" aria-label={t('invite.checking')} />
      </AuthCard>
    )
  }

  if (invite.isError || !invite.data.valid) {
    return (
      <AuthCard title={t('invite.invalidTitle')} lead={t('invite.invalidLead')}>
        <div className="auth-actions">
          <Button asChild size="lg">
            <Link to="/login">{t('invite.toLogin')}</Link>
          </Button>
        </div>
      </AuthCard>
    )
  }

  const group = invite.data.kind === 'group' ? invite.data.groupName : null
  return me ? (
    <AcceptInvite token={token} group={group} />
  ) : (
    <SignupInvite token={token} group={group} />
  )
}

function AcceptInvite({ token, group }: { token: string; group: string | null }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const accept = useAcceptInvite(token)
  return (
    <AuthCard
      title={group ? t('invite.joinTitle', { group }) : t('invite.haveAccountTitle')}
      lead={group ? t('invite.joinLead') : t('invite.haveAccountLead')}
    >
      <FormError error={accept.error} />
      <div className="auth-actions">
        {group ? (
          <Button
            size="lg"
            disabled={accept.isPending}
            onClick={() => accept.mutate(undefined, { onSuccess: () => void navigate({ to: '/', replace: true }) })}
          >
            {t('invite.join')}
          </Button>
        ) : (
          <Button asChild size="lg">
            <Link to="/">{t('invite.toLibrary')}</Link>
          </Button>
        )}
      </div>
    </AuthCard>
  )
}

function SignupInvite({ token, group }: { token: string; group: string | null }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const signup = useSignup(token)
  const [username, setUsername] = useState('')
  const [displayName, setDisplayName] = useState('')
  const [password, setPassword] = useState('')

  const submit = (e: FormEvent) => {
    e.preventDefault()
    signup.mutate(
      { username: username.trim(), displayName: displayName.trim() || username.trim(), password },
      { onSuccess: () => void navigate({ to: '/', replace: true }) },
    )
  }

  return (
    <AuthCard
      title={group ? t('invite.signupGroupTitle', { group }) : t('invite.signupTitle')}
      lead={t('invite.signupLead')}
    >
      <form className="auth-form" onSubmit={submit}>
        <Field label={t('auth.username')} value={username} onChange={setUsername} autoComplete="username" autoFocus required />
        <Field label={t('auth.displayName')} hint={t('auth.displayNameHint')} value={displayName} onChange={setDisplayName} autoComplete="name" />
        <Field label={t('auth.password')} type="password" value={password} onChange={setPassword} autoComplete="new-password" required />
        <FormError error={signup.error} />
        <Button type="submit" size="lg" disabled={signup.isPending}>
          {signup.isPending ? t('invite.creating') : group ? t('invite.signupJoin') : t('invite.signup')}
        </Button>
        <p className="auth-foot">
          {t('invite.haveAccount')} <Link to="/login">{t('invite.toLogin')}</Link>
        </p>
      </form>
    </AuthCard>
  )
}
