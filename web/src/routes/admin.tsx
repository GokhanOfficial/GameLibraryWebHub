import { AdminPage } from '@/components/admin/AdminPage'

/** Route adapter: `/admin`. Lazy-loaded; only admins ever download it (see the route guard). */
export function AdminRoute() {
  return <AdminPage />
}
