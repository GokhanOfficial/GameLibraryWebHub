import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useAdminInvites, useCreateAdminInvite, useRevokeAdminInvite } from '@/api/admin'
import type { InviteKindFilter } from '@/api/types'
import { InvitesPanel } from '@/components/invites/InvitesPanel'
import { Section } from '@/components/page/Page'

/**
 * Every invite on the instance: instance invites that create accounts and group
 * invites that add the newcomer to one group (D8). The server lists one kind per
 * request, so the filter is part of the query.
 */
export function InvitesTab() {
  const { t } = useTranslation()
  const [kind, setKind] = useState<InviteKindFilter>('all')
  const invites = useAdminInvites(kind)
  const create = useCreateAdminInvite()
  const revoke = useRevokeAdminInvite()
  return (
    <Section title={t('admin.invites.title')} lead={t('admin.invites.lead')}>
      <InvitesPanel
        scope="instance"
        invites={invites.data}
        loading={invites.isPending}
        error={invites.isError}
        create={create}
        revoke={revoke}
        defaultUses={1}
        kind={kind}
        onKindChange={setKind}
        showKindColumn
      />
    </Section>
  )
}
