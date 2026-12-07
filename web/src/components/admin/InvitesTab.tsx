import { useTranslation } from 'react-i18next'
import { useAdminInvites, useCreateAdminInvite, useRevokeAdminInvite } from '@/api/admin'
import { InvitesPanel } from '@/components/invites/InvitesPanel'
import { Section } from '@/components/page/Page'

/** Instance invites: single-use, expiring links for new accounts (D8). */
export function InvitesTab() {
  const { t } = useTranslation()
  const invites = useAdminInvites()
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
      />
    </Section>
  )
}
