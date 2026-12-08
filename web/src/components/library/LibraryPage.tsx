import { Link, useNavigate, useSearch } from '@tanstack/react-router'
import { useCallback, useDeferredValue, useEffect, useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { ApiError } from '@/api/client'
import { useLibrary, useMe, useRecent } from '@/api/queries'
import type { Store } from '@/api/types'
import { Button } from '@/components/ui/button'
import { TopBar } from '@/components/shell/TopBar'
import {
  applyFilters,
  countOwnership,
  indexGames,
  storesPresent,
} from '@/lib/library'
import type { LibrarySearch, OwnFilter, SortKey, ViewMode } from '@/lib/search'
import { FilterBar } from './FilterBar'
import { GameGrid } from './GameGrid'
import { RecentStrip } from './RecentStrip'

/** A library (personal or group) with its recent strip, filters and cover wall. */
export function LibraryPage({ scope }: { scope: string }) {
  const { t, i18n } = useTranslation()
  const locale = i18n.resolvedLanguage ?? 'en'
  const me = useMe().data?.user
  const search = useSearch({ strict: false }) as LibrarySearch
  const navigate = useNavigate()
  const snapshotQuery = useLibrary(scope)
  const recentQuery = useRecent(scope)
  const snapshot = snapshotQuery.data

  const own: OwnFilter = search.own ?? 'all'
  // The router hands out new arrays on every navigation (opening a game included); key on the
  // contents so the filtered list is not rebuilt and re-sorted when the filters did not change.
  const storesKey = (search.stores ?? []).join(',')
  const ownersKey = (search.owners ?? []).join(',')
  const stores = useMemo(() => (storesKey ? (storesKey.split(',') as Store[]) : []), [storesKey])
  const owners = useMemo(() => (ownersKey ? ownersKey.split(',').map(Number) : []), [ownersKey])
  const q = search.q ?? ''
  const sort: SortKey = search.sort ?? 'title'
  const view: ViewMode = search.view === 'list' ? 'list' : 'grid'
  const selectedId = search.game ?? null
  const deferredQ = useDeferredValue(q)

  const update = useCallback(
    (patch: Partial<LibrarySearch>, replace = true) => {
      void navigate({
        to: '/l/$scope',
        params: { scope },
        search: (prev: LibrarySearch) => ({ ...prev, ...patch }),
        replace,
        resetScroll: false,
      })
    },
    [navigate, scope],
  )

  const index = useMemo(() => (snapshot ? indexGames(snapshot.games) : []), [snapshot])
  const members = useMemo(() => snapshot?.summary.members ?? [], [snapshot])
  const memberMap = useMemo(() => new Map(members.map((m) => [m.userId, m])), [members])
  const group = snapshot?.summary.kind === 'group'
  const counts = useMemo(() => countOwnership(index, members.length), [index, members.length])
  const presentStores = useMemo(() => storesPresent(index), [index])

  const visible = useMemo(
    () => applyFilters(index, { own, stores, owners, q: deferredQ, sort }, members, group, locale),
    [index, own, stores, owners, deferredQ, sort, members, group, locale],
  )

  const libraryName = snapshot
    ? snapshot.summary.kind === 'personal'
      ? t('library.mine')
      : snapshot.summary.name
    : ''
  useEffect(() => {
    document.title = libraryName ? `${libraryName} · GeekGameLibrary` : 'GeekGameLibrary'
    return () => {
      document.title = 'GeekGameLibrary'
    }
  }, [libraryName])

  const toggle = <T,>(list: T[], item: T): T[] | undefined => {
    const next = list.includes(item) ? list.filter((x) => x !== item) : [...list, item]
    return next.length ? next : undefined
  }

  const openFromStrip = (gameId: number) =>
    // Like Vitrin: clear filters so the game is certainly in the list, then open it.
    void navigate({
      to: '/l/$scope',
      params: { scope },
      search: { sort: search.sort, view: search.view, game: gameId },
      replace: false,
      resetScroll: false,
    })

  const select = useCallback(
    (id: number | null) => update({ game: id ?? undefined }, id === null),
    [update],
  )

  return (
    <>
      <TopBar query={q} onQueryChange={(value) => update({ q: value || undefined })} />
      <h1 className="sr-only-v">{libraryName || t('library.loading')}</h1>

      {snapshotQuery.isError ? (
        <LibraryError error={snapshotQuery.error} onRetry={() => void snapshotQuery.refetch()} />
      ) : !snapshot || !me ? (
        <LibrarySkeleton />
      ) : (
        <>
          <RecentStrip
            additions={recentQuery.data ?? []}
            members={memberMap}
            group={group}
            onOpen={openFromStrip}
          />
          <FilterBar
            group={group}
            counts={counts}
            stores={presentStores}
            members={members}
            own={own}
            selectedStores={stores}
            selectedOwners={owners}
            sort={sort}
            view={view}
            shown={visible.length}
            total={index.length}
            meId={me.id}
            onOwn={(value) => update({ own: value === 'all' ? undefined : value })}
            onToggleStore={(s: Store) => update({ stores: toggle(stores, s) })}
            onToggleOwner={(id) => update({ owners: toggle(owners, id) })}
            onSort={(value) => update({ sort: value === 'title' ? undefined : value })}
            onView={(value) => update({ view: value === 'grid' ? undefined : 'list' })}
          />
          <GameGrid
            games={visible}
            members={memberMap}
            group={group}
            view={view}
            scope={scope}
            me={me}
            selectedId={selectedId}
            onSelect={select}
          />
        </>
      )}
    </>
  )
}

function LibraryError({ error, onRetry }: { error: unknown; onRetry: () => void }) {
  const { t } = useTranslation()
  const notFound = error instanceof ApiError && error.status === 404
  return (
    <div className="empty" role="alert">
      <b>{notFound ? t('library.notFound') : t('library.error')}</b>
      <div className="mt-4 flex justify-center gap-2">
        {notFound ? (
          <Button asChild>
            <Link to="/">{t('library.goHome')}</Link>
          </Button>
        ) : (
          <Button onClick={onRetry}>{t('library.retry')}</Button>
        )}
      </div>
    </div>
  )
}

function LibrarySkeleton() {
  const { t } = useTranslation()
  return (
    <div role="status" aria-label={t('library.loading')}>
      <div className="skeleton" style={{ height: 38, width: 420, maxWidth: '100%', borderRadius: 99, marginBottom: 18 }} />
      <div className="skeleton-grid">
        {Array.from({ length: 12 }, (_, i) => (
          <div key={i} className="skeleton" style={{ aspectRatio: '2 / 3' }} />
        ))}
      </div>
    </div>
  )
}
