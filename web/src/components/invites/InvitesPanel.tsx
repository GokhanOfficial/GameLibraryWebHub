import type { UseMutationResult } from '@tanstack/react-query'
import { Link2, ShieldAlert } from 'lucide-react'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import type { Invite, InviteCreateBody, InviteCreated, InviteKindFilter, InviteStatus } from '@/api/types'
import { Notice } from '@/components/page/Page'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { ConfirmDialog } from '@/components/ui/confirm-dialog'
import { CopyField } from '@/components/ui/copy-field'
import { Field, SelectField } from '@/components/ui/fields'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { useToast } from '@/components/ui/toast'
import { errorText } from '@/lib/errors'
import { formatDate } from '@/lib/format'

const EXPIRY_HOURS = [24, 72, 168, 720] as const
const KINDS: readonly InviteKindFilter[] = ['all', 'instance', 'group']
const TONE: Record<InviteStatus, 'ok' | 'neutral' | 'warn' | 'danger'> = {
  active: 'ok',
  used: 'neutral',
  expired: 'warn',
  revoked: 'danger',
}

type Props = {
  scope: 'group' | 'instance'
  invites: Invite[] | undefined
  loading: boolean
  error: unknown
  create: UseMutationResult<InviteCreated, Error, InviteCreateBody>
  revoke: UseMutationResult<void, Error, number>
  /** Initial "uses" value: a group link serves a few friends, an instance link one newcomer. */
  defaultUses: number
  /** Admin tab: filter across instance and group invites (the server lists one kind per request). */
  kind?: InviteKindFilter
  onKindChange?: (kind: InviteKindFilter) => void
  /** Admin tab: name the group each invite belongs to, or "whole instance". */
  showKindColumn?: boolean
}

/**
 * Create / list / revoke invite links. The URL of a new link is shown once, in a
 * panel that stays until dismissed, because the server never returns it again.
 */
export function InvitesPanel({
  scope,
  invites,
  loading,
  error,
  create,
  revoke,
  defaultUses,
  kind,
  onKindChange,
  showKindColumn = false,
}: Props) {
  const { t, i18n } = useTranslation()
  const locale = i18n.resolvedLanguage ?? 'en'
  const toast = useToast()
  const [uses, setUses] = useState(String(defaultUses))
  const [hours, setHours] = useState('168')
  const [usesError, setUsesError] = useState<string | null>(null)
  const [created, setCreated] = useState<InviteCreated | null>(null)
  const [revoking, setRevoking] = useState<Invite | null>(null)

  const submit = (e: FormEvent) => {
    e.preventDefault()
    const maxUses = Number(uses)
    if (!Number.isInteger(maxUses) || maxUses < 1 || maxUses > 50) {
      setUsesError(t('invites.usesRange'))
      return
    }
    setUsesError(null)
    create.mutate(
      { maxUses, expiresInHours: Number(hours) },
      { onSuccess: (res) => setCreated(res) },
    )
  }

  return (
    <div className="invites">
      {created && (
        <div className="reveal" role="region" aria-label={t('invites.reveal.title')}>
          <div className="reveal-head">
            <ShieldAlert size={20} strokeWidth={2.2} aria-hidden="true" />
            <div>
              <h3>{t('invites.reveal.title')}</h3>
              <p>{t('invites.reveal.once')}</p>
            </div>
          </div>
          <CopyField label={t('invites.reveal.label')} value={created.url} />
          <p className="reveal-meta">
            {t('invites.reveal.meta', {
              count: created.invite.maxUses,
              date: formatDate(created.invite.expiresAt, locale),
            })}
          </p>
          <div className="reveal-foot">
            <Button onClick={() => setCreated(null)}>{t('invites.reveal.done')}</Button>
          </div>
        </div>
      )}

      {kind && onKindChange && (
        <div className="invite-filter">
          <span className="dim">{t('admin.invites.filterLabel')}</span>
          <ToggleGroup
            type="single"
            value={kind}
            onValueChange={(next) => next && onKindChange(next as InviteKindFilter)}
            aria-label={t('admin.invites.filterLabel')}
            className="vt-text"
          >
            {KINDS.map((k) => (
              <ToggleGroupItem key={k} value={k}>
                {t(`invites.kind.${k}`)}
              </ToggleGroupItem>
            ))}
          </ToggleGroup>
        </div>
      )}

      <form className="invite-form" onSubmit={submit} noValidate>
        <Field
          label={t('invites.uses')}
          type="number"
          min={1}
          max={50}
          inputMode="numeric"
          value={uses}
          onChange={(v) => {
            setUses(v)
            setUsesError(null)
          }}
          hint={scope === 'group' ? t('invites.usesHintGroup') : t('invites.usesHintInstance')}
          error={usesError}
        />
        <SelectField
          label={t('invites.validFor')}
          value={hours}
          onChange={setHours}
          options={EXPIRY_HOURS.map((h) => ({ value: String(h), label: t('invites.days', { count: h / 24 }) }))}
        />
        <div className="invite-submit">
          <Button type="submit" disabled={create.isPending}>
            <Link2 size={16} strokeWidth={2.2} aria-hidden="true" />
            {create.isPending ? t('common.working') : t('invites.create')}
          </Button>
        </div>
      </form>
      {create.error && (
        <p className="auth-error" role="alert">
          {errorText(t, create.error)}
        </p>
      )}

      {loading ? (
        <Notice role="status">{t('common.loading')}</Notice>
      ) : error ? (
        <Notice role="alert">{t('invites.loadError')}</Notice>
      ) : !invites || invites.length === 0 ? (
        <Notice>{t('invites.none')}</Notice>
      ) : (
        <ul className="rows">
          {invites.map((inv) => (
            <li key={inv.id} className="row-item">
              <div className="row-main">
                <div className="row-title">
                  <Badge tone={TONE[inv.status]}>{t(`invites.status.${inv.status}`)}</Badge>
                  {showKindColumn && (
                    <span className="row-kind">
                      {inv.kind === 'group' && inv.groupName
                        ? inv.groupName
                        : t('invites.wholeInstance')}
                    </span>
                  )}
                  <b>{t('invites.used', { used: inv.useCount, max: inv.maxUses })}</b>
                </div>
                <p className="row-sub">
                  {inv.status === 'expired'
                    ? t('invites.expiredOn', { date: formatDate(inv.expiresAt, locale) })
                    : t('invites.expiresOn', { date: formatDate(inv.expiresAt, locale) })}
                  <span aria-hidden="true"> · </span>
                  {t('invites.createdBy', { name: inv.createdBy, date: formatDate(inv.createdAt, locale) })}
                </p>
              </div>
              {inv.status === 'active' && (
                <Button
                  size="sm"
                  variant="danger-outline"
                  onClick={() => {
                    revoke.reset()
                    setRevoking(inv)
                  }}
                >
                  {t('invites.revoke')}
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}

      <ConfirmDialog
        open={revoking !== null}
        onOpenChange={(open) => !open && setRevoking(null)}
        danger
        title={t('invites.revokeConfirm.title')}
        description={t('invites.revokeConfirm.body')}
        confirmLabel={t('invites.revoke')}
        pending={revoke.isPending}
        error={revoke.error}
        onConfirm={() =>
          revoking &&
          revoke.mutate(revoking.id, {
            onSuccess: () => {
              toast(t('invites.revoked'))
              setRevoking(null)
            },
          })
        }
      />
    </div>
  )
}
