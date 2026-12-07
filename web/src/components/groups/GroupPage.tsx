import { Link, useNavigate } from '@tanstack/react-router'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { ApiError } from '@/api/client'
import {
  useCreateGroupInvite,
  useDeleteGroup,
  useGroup,
  useGroupInvites,
  useRemoveMember,
  useRenameGroup,
  useRevokeGroupInvite,
} from '@/api/groups'
import { useMe } from '@/api/queries'
import type { Group } from '@/api/types'
import { InvitesPanel } from '@/components/invites/InvitesPanel'
import { Notice, Page, Section } from '@/components/page/Page'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { ConfirmDialog } from '@/components/ui/confirm-dialog'
import { Field } from '@/components/ui/fields'
import { useToast } from '@/components/ui/toast'
import { errorText } from '@/lib/errors'
import { MembersSection } from './MembersSection'

/** `/groups/$id`: manage one group. Members see the roster and can leave; the owner can do the rest. */
export function GroupPage({ id }: { id: number }) {
  const { t } = useTranslation()
  const query = useGroup(id)
  const me = useMe().data?.user
  const group = query.data

  if (query.isPending || !me) {
    return (
      <Page title={t('groups.page.title')} back={{ to: '/groups', label: t('groups.back') }}>
        <Notice role="status">{t('common.loading')}</Notice>
      </Page>
    )
  }
  if (!group) {
    const notFound = query.error instanceof ApiError && query.error.status === 404
    return (
      <Page title={t('groups.page.title')} back={{ to: '/groups', label: t('groups.back') }}>
        <div className="empty-card" role="alert">
          <b>{notFound ? t('groups.notFound') : t('groups.page.error')}</b>
          <Button asChild>
            <Link to="/groups">{t('groups.back')}</Link>
          </Button>
        </div>
      </Page>
    )
  }
  const owner = group.role === 'owner'

  return (
    <Page
      title={group.name}
      back={{ to: '/groups', label: t('groups.back') }}
      lead={
        <span className="lead-badges">
          <Badge tone={owner ? 'accent' : 'neutral'}>{t(`groups.role.${group.role}`)}</Badge>
          {t('groups.members', { count: group.memberCount })}
        </span>
      }
      actions={
        <Button asChild variant="outline">
          <Link to="/l/$scope" params={{ scope: `group-${group.id}` }} search={{}}>
            {t('groups.openLibrary')}
          </Link>
        </Button>
      }
    >
      {owner && <RenameSection group={group} />}
      <MembersSection group={group} meId={me.id} />
      {owner && <InviteSection groupId={group.id} />}
      <DangerSection group={group} meId={me.id} />
    </Page>
  )
}

function RenameSection({ group }: { group: Group }) {
  const { t } = useTranslation()
  const toast = useToast()
  const rename = useRenameGroup(group.id)
  const [name, setName] = useState(group.name)
  const [localError, setLocalError] = useState<string | null>(null)
  const trimmed = name.trim()

  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (trimmed.length < 1 || trimmed.length > 64) {
      setLocalError(t('errors.group_name_length'))
      return
    }
    rename.mutate(trimmed, { onSuccess: () => toast(t('groups.renamed')) })
  }

  return (
    <Section title={t('groups.rename.title')}>
      <form className="inline-form" onSubmit={submit} noValidate>
        <Field
          label={t('groups.create.name')}
          value={name}
          onChange={(v) => {
            setName(v)
            setLocalError(null)
            if (rename.error) rename.reset()
          }}
          className="sr-label"
          maxLength={64}
          autoComplete="off"
          error={localError ?? (rename.error ? errorText(t, rename.error) : null)}
        />
        <div className="inline-submit">
          <Button type="submit" disabled={rename.isPending || trimmed === group.name || !trimmed}>
            {rename.isPending ? t('common.saving') : t('common.save')}
          </Button>
        </div>
      </form>
    </Section>
  )
}

function InviteSection({ groupId }: { groupId: number }) {
  const { t } = useTranslation()
  const invites = useGroupInvites(groupId, true)
  const create = useCreateGroupInvite(groupId)
  const revoke = useRevokeGroupInvite(groupId)
  return (
    <Section title={t('groups.invites.title')} lead={t('groups.invites.lead')}>
      <InvitesPanel
        scope="group"
        invites={invites.data}
        loading={invites.isPending}
        error={invites.isError}
        create={create}
        revoke={revoke}
        defaultUses={5}
      />
    </Section>
  )
}

function DangerSection({ group, meId }: { group: Group; meId: number }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const toast = useToast()
  const owner = group.role === 'owner'
  const leave = useRemoveMember(group.id)
  const del = useDeleteGroup(group.id)
  const [leaving, setLeaving] = useState(false)
  const [deleting, setDeleting] = useState(false)

  const done = (message: string) => {
    toast(message)
    void navigate({ to: '/groups', replace: true })
  }

  return (
    <Section title={t('groups.danger.title')} tone="danger">
      {!owner && (
        <div className="danger-row">
          <div>
            <b>{t('groups.leave.title')}</b>
            <p>{t('groups.leave.body')}</p>
          </div>
          <Button
            variant="danger-outline"
            onClick={() => {
              leave.reset()
              setLeaving(true)
            }}
          >
            {t('groups.leave.button')}
          </Button>
        </div>
      )}
      {owner && (
        <>
          {group.memberCount > 1 && (
            <div className="danger-row">
              <div>
                <b>{t('groups.leave.title')}</b>
                <p>{t('groups.leave.ownerBody')}</p>
              </div>
            </div>
          )}
          <div className="danger-row">
            <div>
              <b>{t('groups.delete.title')}</b>
              <p>{t('groups.delete.body')}</p>
            </div>
            <Button
              variant="danger"
              onClick={() => {
                del.reset()
                setDeleting(true)
              }}
            >
              {t('groups.delete.button')}
            </Button>
          </div>
        </>
      )}

      <ConfirmDialog
        open={leaving}
        onOpenChange={setLeaving}
        danger
        title={t('groups.leave.confirmTitle', { group: group.name })}
        description={t('groups.leave.confirmBody')}
        confirmLabel={t('groups.leave.button')}
        pending={leave.isPending}
        error={leave.error}
        onConfirm={() =>
          leave.mutate(meId, { onSuccess: () => done(t('groups.leave.left', { group: group.name })) })
        }
      />
      <ConfirmDialog
        open={deleting}
        onOpenChange={setDeleting}
        danger
        phrase={group.name}
        title={t('groups.delete.confirmTitle', { group: group.name })}
        description={t('groups.delete.confirmBody')}
        confirmLabel={t('groups.delete.button')}
        pending={del.isPending}
        error={del.error}
        onConfirm={() => del.mutate(undefined, { onSuccess: () => done(t('groups.delete.deleted', { group: group.name })) })}
      />
    </Section>
  )
}
