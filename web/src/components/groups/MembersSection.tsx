import { Crown, UserPlus } from 'lucide-react'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useAddMember, useRemoveMember, useTransferOwner } from '@/api/groups'
import type { Group, GroupMember } from '@/api/types'
import { Avatar } from '@/components/member/Avatar'
import { Section } from '@/components/page/Page'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { ConfirmDialog } from '@/components/ui/confirm-dialog'
import { Field } from '@/components/ui/fields'
import { useToast } from '@/components/ui/toast'
import { errorText } from '@/lib/errors'
import { formatDate } from '@/lib/format'

type Props = { group: Group; meId: number }

/** Member list with owner-only add, remove and transfer. */
export function MembersSection({ group, meId }: Props) {
  const { t, i18n } = useTranslation()
  const locale = i18n.resolvedLanguage ?? 'en'
  const toast = useToast()
  const owner = group.role === 'owner'
  const add = useAddMember(group.id)
  const remove = useRemoveMember(group.id)
  const transfer = useTransferOwner(group.id)
  const [username, setUsername] = useState('')
  const [removing, setRemoving] = useState<GroupMember | null>(null)
  const [transferring, setTransferring] = useState<GroupMember | null>(null)

  const members = [...(group.members ?? [])].sort(
    (a, b) => Number(b.role === 'owner') - Number(a.role === 'owner') || a.joinedAt.localeCompare(b.joinedAt),
  )

  const submit = (e: FormEvent) => {
    e.preventDefault()
    const name = username.trim()
    if (!name) return
    add.mutate(name, {
      onSuccess: () => {
        toast(t('groups.members.added', { name }))
        setUsername('')
      },
    })
  }

  return (
    <Section title={t('groups.members.title')} lead={t('groups.members.lead')}>
      {owner && (
        <form className="inline-form" onSubmit={submit} noValidate>
          <Field
            label={t('groups.members.addLabel')}
            value={username}
            onChange={(v) => {
              setUsername(v)
              if (add.error) add.reset()
            }}
            autoComplete="off"
            hint={t('groups.members.addHint')}
            error={add.error ? errorText(t, add.error) : null}
          />
          <div className="inline-submit">
            <Button type="submit" disabled={add.isPending || !username.trim()}>
              <UserPlus size={16} strokeWidth={2.2} aria-hidden="true" />
              {add.isPending ? t('common.working') : t('groups.members.add')}
            </Button>
          </div>
        </form>
      )}

      <ul className="rows" aria-label={t('groups.members.title')}>
        {members.map((m) => {
          const self = m.userId === meId
          return (
            <li key={m.userId} className="row-item">
              <Avatar name={m.displayName} hue={m.avatarHue} size={40} decorative />
              <div className="row-main">
                <div className="row-title">
                  <b>{m.displayName}</b>
                  {self && <span className="you">{t('common.you')}</span>}
                  {m.role === 'owner' ? (
                    <Badge tone="accent">
                      <Crown size={11} strokeWidth={2.4} aria-hidden="true" />
                      {t('groups.role.owner')}
                    </Badge>
                  ) : (
                    <Badge>{t('groups.role.member')}</Badge>
                  )}
                </div>
                <p className="row-sub">{t('groups.members.joined', { date: formatDate(m.joinedAt, locale) })}</p>
              </div>
              {owner && !self && m.role !== 'owner' && (
                <div className="row-acts">
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => {
                      transfer.reset()
                      setTransferring(m)
                    }}
                  >
                    {t('groups.members.makeOwner')}
                    <span className="sr-only-v"> {m.displayName}</span>
                  </Button>
                  <Button
                    size="sm"
                    variant="danger-outline"
                    onClick={() => {
                      remove.reset()
                      setRemoving(m)
                    }}
                  >
                    {t('groups.members.remove')}
                    <span className="sr-only-v"> {m.displayName}</span>
                  </Button>
                </div>
              )}
            </li>
          )
        })}
      </ul>

      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(open) => !open && setRemoving(null)}
        danger
        title={t('groups.members.removeConfirm.title', { name: removing?.displayName ?? '' })}
        description={t('groups.members.removeConfirm.body', { group: group.name })}
        confirmLabel={t('groups.members.remove')}
        pending={remove.isPending}
        error={remove.error}
        onConfirm={() =>
          removing &&
          remove.mutate(removing.userId, {
            onSuccess: () => {
              toast(t('groups.members.removed', { name: removing.displayName }))
              setRemoving(null)
            },
          })
        }
      />
      <ConfirmDialog
        open={transferring !== null}
        onOpenChange={(open) => !open && setTransferring(null)}
        title={t('groups.members.transferConfirm.title', { name: transferring?.displayName ?? '' })}
        description={t('groups.members.transferConfirm.body', { name: transferring?.displayName ?? '', group: group.name })}
        confirmLabel={t('groups.members.transferConfirm.confirm')}
        pending={transfer.isPending}
        error={transfer.error}
        onConfirm={() =>
          transferring &&
          transfer.mutate(transferring.userId, {
            onSuccess: () => {
              toast(t('groups.members.transferred', { name: transferring.displayName }))
              setTransferring(null)
            },
          })
        }
      />
    </Section>
  )
}
