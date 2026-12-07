import { useNavigate } from '@tanstack/react-router'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useCreateGroup } from '@/api/groups'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Field } from '@/components/ui/fields'
import { useToast } from '@/components/ui/toast'
import { errorText } from '@/lib/errors'

type Props = { open: boolean; onOpenChange: (open: boolean) => void }

/** New group; on success the manage page opens so members and invites can be added right away. */
export function CreateGroupDialog({ open, onOpenChange }: Props) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      {open && <CreateBody onClose={() => onOpenChange(false)} />}
    </Dialog>
  )
}

// Mounted only while open so the form always starts empty.
function CreateBody({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const toast = useToast()
  const create = useCreateGroup()
  const [name, setName] = useState('')
  const [localError, setLocalError] = useState<string | null>(null)

  const submit = (e: FormEvent) => {
    e.preventDefault()
    const trimmed = name.trim()
    if (trimmed.length < 1 || trimmed.length > 64) {
      setLocalError(t('errors.group_name_length'))
      return
    }
    create.mutate(trimmed, {
      onSuccess: ({ group }) => {
        toast(t('groups.created', { name: group.name }))
        onClose()
        void navigate({ to: '/groups/$id', params: { id: String(group.id) } })
      },
    })
  }

  return (
    <DialogContent title={t('groups.create.title')} description={t('groups.create.lead')} size="sm" locked={create.isPending}>
      <form className="form-stack" onSubmit={submit} noValidate>
        <Field
          label={t('groups.create.name')}
          value={name}
          onChange={(v) => {
            setName(v)
            setLocalError(null)
          }}
          maxLength={64}
          autoComplete="off"
          autoFocus
          hint={t('groups.create.nameHint')}
          error={localError ?? (create.error ? errorText(t, create.error) : null)}
        />
        <div className="dlg-foot">
          <Button type="button" variant="outline" onClick={onClose} disabled={create.isPending}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" disabled={create.isPending}>
            {create.isPending ? t('common.working') : t('groups.create.submit')}
          </Button>
        </div>
      </form>
    </DialogContent>
  )
}
