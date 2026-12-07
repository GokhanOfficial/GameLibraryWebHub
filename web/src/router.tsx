import { createRootRoute, createRoute, createRouter, Outlet } from '@tanstack/react-router'
import { LanguageToggle } from '@/components/language-toggle'
import { ThemeToggle } from '@/components/theme-toggle'
import { HomePage } from '@/routes/home'

const rootRoute = createRootRoute({
  component: () => (
    <div className="mx-auto flex min-h-screen max-w-3xl flex-col gap-8 px-4 py-6">
      <header className="flex items-center justify-end gap-2">
        <LanguageToggle />
        <ThemeToggle />
      </header>
      <main className="flex-1">
        <Outlet />
      </main>
    </div>
  ),
})

const indexRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/',
  component: HomePage,
})

const routeTree = rootRoute.addChildren([indexRoute])

export const router = createRouter({ routeTree })

declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router
  }
}
