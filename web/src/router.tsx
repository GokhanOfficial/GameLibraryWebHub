import type { QueryClient } from '@tanstack/react-query'
import {
  createRootRouteWithContext,
  createRoute,
  createRouter,
  lazyRouteComponent,
  Outlet,
  redirect,
} from '@tanstack/react-router'
import { librariesQuery, meQuery, setupStatusQuery } from '@/api/queries'
import { NotFound } from '@/components/auth/NotFound'
import { AppShell } from '@/components/shell/AppShell'
import { defaultScope } from '@/lib/scope'
import {
  parseSearch,
  stringifySearch,
  validateAccountsSearch,
  validateAdminSearch,
  validateFreeSearch,
  validateLibrarySearch,
} from '@/lib/search'

type RouterContext = { queryClient: QueryClient }

const rootRoute = createRootRouteWithContext<RouterContext>()({
  component: Outlet,
  notFoundComponent: NotFound,
})

// Authenticated area: rail + content. Sends visitors to setup or login first.
const appRoute = createRoute({
  getParentRoute: () => rootRoute,
  id: 'app',
  beforeLoad: async ({ context: { queryClient } }) => {
    // A cached session proves setup is done, so only probe it when there is none.
    if (!queryClient.getQueryData(meQuery.queryKey)) {
      const status = await queryClient.ensureQueryData(setupStatusQuery)
      if (status.needsSetup) throw redirect({ to: '/setup' })
    }
    const me = await queryClient.ensureQueryData(meQuery)
    if (!me) throw redirect({ to: '/login' })
  },
  component: AppShell,
})

// "/" shows the default library (D4); redirect so the URL names it.
const indexRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/',
  beforeLoad: async ({ context: { queryClient } }) => {
    const [me, libraries] = await Promise.all([
      queryClient.ensureQueryData(meQuery),
      queryClient.ensureQueryData(librariesQuery),
    ])
    if (!me) throw redirect({ to: '/login' })
    throw redirect({
      to: '/l/$scope',
      params: { scope: defaultScope(me.user, libraries) },
      search: {},
      replace: true,
    })
  },
})

const libraryRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/l/$scope',
  validateSearch: validateLibrarySearch,
  component: lazyRouteComponent(() => import('./routes/library'), 'LibraryRoute'),
})

const freeRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/free',
  validateSearch: validateFreeSearch,
  component: lazyRouteComponent(() => import('./routes/free'), 'FreeRoute'),
})

const accountsRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/accounts',
  validateSearch: validateAccountsSearch,
  component: lazyRouteComponent(() => import('./routes/accounts'), 'AccountsRoute'),
})

const groupsRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/groups',
  component: lazyRouteComponent(() => import('./routes/groups'), 'GroupsRoute'),
})

const groupRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/groups/$id',
  component: lazyRouteComponent(() => import('./routes/groups'), 'GroupRoute'),
})

const settingsRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/settings',
  component: lazyRouteComponent(() => import('./routes/settings'), 'SettingsRoute'),
})

// Admin only: other roles are sent home before the admin chunk is even requested.
const adminRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/admin',
  validateSearch: validateAdminSearch,
  beforeLoad: async ({ context: { queryClient } }) => {
    const me = await queryClient.ensureQueryData(meQuery)
    if (me?.user.role !== 'admin') throw redirect({ to: '/' })
  },
  component: lazyRouteComponent(() => import('./routes/admin'), 'AdminRoute'),
})

const setupRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/setup',
  beforeLoad: async ({ context: { queryClient } }) => {
    const status = await queryClient.ensureQueryData(setupStatusQuery)
    if (!status.needsSetup) throw redirect({ to: '/login' })
  },
  component: lazyRouteComponent(() => import('./routes/setup'), 'SetupPage'),
})

const loginRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/login',
  beforeLoad: async ({ context: { queryClient } }) => {
    const status = await queryClient.ensureQueryData(setupStatusQuery)
    if (status.needsSetup) throw redirect({ to: '/setup' })
    if (await queryClient.ensureQueryData(meQuery)) throw redirect({ to: '/' })
  },
  component: lazyRouteComponent(() => import('./routes/login'), 'LoginPage'),
})

const inviteRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/invite/$token',
  component: lazyRouteComponent(() => import('./routes/invite'), 'InviteRoute'),
})

const routeTree = rootRoute.addChildren([
  appRoute.addChildren([indexRoute, libraryRoute, freeRoute, accountsRoute, groupsRoute, groupRoute, settingsRoute, adminRoute]),
  setupRoute,
  loginRoute,
  inviteRoute,
])

export function createAppRouter(queryClient: QueryClient) {
  return createRouter({
    routeTree,
    context: { queryClient },
    parseSearch,
    stringifySearch,
    defaultPreload: 'intent',
    // Back/Forward return to where the page was; new routes still start at the top.
    scrollRestoration: true,
  })
}

declare module '@tanstack/react-router' {
  interface Register {
    router: ReturnType<typeof createAppRouter>
  }
}
