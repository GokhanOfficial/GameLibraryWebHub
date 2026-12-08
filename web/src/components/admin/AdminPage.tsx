import { useNavigate, useSearch } from '@tanstack/react-router'
import { Tabs } from 'radix-ui'
import { useTranslation } from 'react-i18next'
import { Page } from '@/components/page/Page'
import { ADMIN_TABS, type AdminSearch, type AdminTab } from '@/lib/search'
import { InvitesTab } from './InvitesTab'
import { MatchingTab } from './MatchingTab'
import { SettingsTab } from './SettingsTab'
import { SyncTab } from './SyncTab'
import { UsersTab } from './UsersTab'

/** `/admin`: users, instance invites, runtime settings, sync overview and game matching. The route guard keeps non-admins out. */
export function AdminPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const search = useSearch({ strict: false }) as AdminSearch
  const tab: AdminTab = search.tab ?? 'users'

  return (
    <Page title={t('admin.title')} lead={t('admin.lead')} wide>
      <Tabs.Root
        value={tab}
        onValueChange={(next) =>
          void navigate({
            to: '/admin',
            search: next === 'users' ? {} : { tab: next as Exclude<AdminTab, 'users'> },
            replace: true,
            resetScroll: false,
          })
        }
      >
        <Tabs.List className="tabs" aria-label={t('admin.title')}>
          {ADMIN_TABS.map((k) => (
            <Tabs.Trigger key={k} value={k} className="pill">
              {t(`admin.tabs.${k}`)}
            </Tabs.Trigger>
          ))}
        </Tabs.List>
        <Tabs.Content value="users">
          <UsersTab />
        </Tabs.Content>
        <Tabs.Content value="invites">
          <InvitesTab />
        </Tabs.Content>
        <Tabs.Content value="settings">
          <SettingsTab />
        </Tabs.Content>
        <Tabs.Content value="sync">
          <SyncTab />
        </Tabs.Content>
        <Tabs.Content value="matching">
          <MatchingTab />
        </Tabs.Content>
      </Tabs.Root>
    </Page>
  )
}
