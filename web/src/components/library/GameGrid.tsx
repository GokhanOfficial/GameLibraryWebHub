import { useQueryClient } from '@tanstack/react-query'
import { useWindowVirtualizer } from '@tanstack/react-virtual'
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { gameQuery } from '@/api/queries'
import type { GameCard as GameCardData, Member, User } from '@/api/types'
import { GameDetail } from '@/components/detail/GameDetail'
import { MOBILE_QUERY, useMediaQuery } from '@/hooks/use-media-query'
import { useElementWidth } from '@/hooks/use-element-width'
import { cssVars } from '@/lib/members'
import type { ViewMode } from '@/lib/search'
import { GameCard, GameRow } from './GameCard'

type Props = {
  games: GameCardData[]
  members: ReadonlyMap<number, Member>
  group: boolean
  view: ViewMode
  scope: string
  me: User
  selectedId: number | null
  onSelect: (id: number | null) => void
}

type Item =
  | { kind: 'row'; start: number; end: number }
  | { kind: 'panel'; anchored: boolean }

const PANEL_ID = 'game-detail-panel'
/** How long the pointer rests on a tile before its detail is prefetched. */
const HOVER_INTENT_MS = 100

/** Layout constants matching the Vitrin CSS (desktop / mobile). */
function metrics(mobile: boolean) {
  return mobile
    ? { minW: 100, gap: 10, cap: 24 + 6, rowGap: 16 }
    : { minW: 150, gap: 16, cap: 30 + 8, rowGap: 22 }
}

/**
 * Virtualized cover wall. Rows are positioned by the window virtualizer; the
 * detail panel is a virtual item inserted after the selected tile's row, as in
 * Vitrin. Keyboard navigation is a roving tabindex with arrow keys, and the
 * "glide cursor" is a single element moved imperatively.
 */
export function GameGrid({ games, members, group, view, scope, me, selectedId, onSelect }: Props) {
  const { t } = useTranslation()
  const mobile = useMediaQuery(MOBILE_QUERY)
  const [wallRef, width] = useElementWidth<HTMLDivElement>()
  const cursorRef = useRef<HTMLDivElement>(null)
  const [activeId, setActiveId] = useState<number | null>(null)
  // A tile to focus once it is mounted; `scroll` says whether to bring it into view.
  const pendingFocus = useRef<{ id: number; scroll: boolean } | null>(null)
  // The detail that is already open on load (deep link) or was animated before does not replay its entrance.
  const [animatedId, setAnimatedId] = useState<number | null>(selectedId)

  const list = view === 'list'
  const m = metrics(mobile)
  const cols = list ? 1 : Math.max(1, Math.floor((width + m.gap) / (m.minW + m.gap)))
  const tileW = width > 0 ? (width - m.gap * (cols - 1)) / cols : m.minW
  const rowEstimate = list ? 64 + 6 : tileW * 1.5 + m.cap + m.rowGap

  const selectedIndex = useMemo(
    () => (selectedId === null ? -1 : games.findIndex((g) => g.id === selectedId)),
    [games, selectedId],
  )

  const items = useMemo<Item[]>(() => {
    const rows = Math.ceil(games.length / cols)
    const out: Item[] = []
    const panelAfter = selectedIndex >= 0 ? Math.floor(selectedIndex / cols) : -1
    if (selectedId !== null && selectedIndex < 0) out.push({ kind: 'panel', anchored: false })
    for (let r = 0; r < rows; r++) {
      out.push({ kind: 'row', start: r * cols, end: Math.min(games.length, (r + 1) * cols) })
      if (r === panelAfter) out.push({ kind: 'panel', anchored: true })
    }
    return out
  }, [games.length, cols, selectedIndex, selectedId])

  const scrollMargin = useWallOffset(wallRef)
  const virtualizer = useWindowVirtualizer({
    count: items.length,
    estimateSize: (i) => (items[i]?.kind === 'panel' ? 560 : rowEstimate),
    overscan: 2,
    scrollMargin,
    getItemKey: (i) => {
      const it = items[i]
      return it?.kind === 'panel' ? 'panel' : `r${it?.kind === 'row' ? it.start : i}`
    },
  })
  const virtualItems = virtualizer.getVirtualItems()

  const panelItemIndex = items.findIndex((it) => it.kind === 'panel')

  // Which tiles are mounted decides the single tabbable tile (roving tabindex).
  const firstRendered = useMemo(() => {
    for (const vi of virtualItems) {
      const it = items[vi.index]
      if (it?.kind === 'row') return games[it.start]?.id ?? null
    }
    return null
  }, [virtualItems, items, games])
  const activeRendered = useMemo(() => {
    if (activeId === null) return false
    const idx = games.findIndex((g) => g.id === activeId)
    if (idx < 0) return false
    return virtualItems.some((vi) => {
      const it = items[vi.index]
      return it?.kind === 'row' && idx >= it.start && idx < it.end
    })
  }, [activeId, games, virtualItems, items])
  const tabbableId = selectedIndex >= 0 ? selectedId : activeRendered ? activeId : firstRendered

  /* ---- glide cursor ---- */
  const hideCursor = useCallback(() => cursorRef.current?.classList.remove('on'), [])
  const moveCursor = useCallback(
    (tile: HTMLElement | null) => {
      const cursor = cursorRef.current
      const wall = wallRef.current
      if (!cursor || !wall || !tile || list) return hideCursor()
      const art = tile.querySelector<HTMLElement>('.art')
      if (!art) return hideCursor()
      const a = art.getBoundingClientRect()
      const w = wall.getBoundingClientRect()
      cursor.style.width = `${a.width + 10}px`
      cursor.style.height = `${a.height + 10}px`
      cursor.style.transform = `translate(${a.left - w.left - 5}px, ${a.top - w.top - 5}px)`
      cursor.classList.add('on')
    },
    [wallRef, list, hideCursor],
  )

  useEffect(() => {
    hideCursor()
  }, [width, view, games, hideCursor])

  const tileOf = (target: EventTarget | null) =>
    target instanceof Element ? target.closest<HTMLElement>('[data-tile]') : null

  const focusTile = useCallback(
    (id: number, scroll: boolean) => {
      const el = wallRef.current?.querySelector<HTMLElement>(`[data-gid="${id}"]`)
      if (!el) return false
      el.focus({ preventScroll: true })
      if (scroll) el.scrollIntoView({ block: 'nearest' })
      return true
    },
    [wallRef],
  )

  // After an arrow key moved to a tile that may not be mounted yet, focus it once it is.
  useLayoutEffect(() => {
    const pending = pendingFocus.current
    if (pending && focusTile(pending.id, pending.scroll)) pendingFocus.current = null
  }, [virtualItems, focusTile])

  const itemIndexOfGame = (gameIndex: number) => {
    const start = Math.floor(gameIndex / cols) * cols
    return items.findIndex((it) => it.kind === 'row' && it.start === start)
  }

  const onKeyDown = (e: React.KeyboardEvent) => {
    const tile = tileOf(e.target)
    const idAttr = tile?.dataset.gid
    if (!tile || !idAttr) return
    const i = games.findIndex((g) => g.id === Number(idAttr))
    if (i < 0) return
    let j: number | null = null
    switch (e.key) {
      case 'ArrowRight': j = i + 1; break
      case 'ArrowLeft': j = i - 1; break
      case 'ArrowDown': j = i + cols; break
      case 'ArrowUp': j = i - cols; break
      case 'Home': j = 0; break
      case 'End': j = games.length - 1; break
    }
    if (j === null) return
    e.preventDefault()
    const next = games[Math.max(0, Math.min(games.length - 1, j))]
    if (!next) return
    setActiveId(next.id)
    pendingFocus.current = { id: next.id, scroll: true }
    if (!focusTile(next.id, true)) {
      virtualizer.scrollToIndex(itemIndexOfGame(games.indexOf(next)), { align: 'auto' })
    } else pendingFocus.current = null
  }

  /* ---- selection ---- */
  const closeAndRestoreFocus = useCallback(() => {
    const id = selectedId
    onSelect(null)
    if (id !== null) {
      setActiveId(id)
      const pending = { id, scroll: false }
      pendingFocus.current = pending
      requestAnimationFrame(() => {
        if (pendingFocus.current !== pending) return
        // Dropped even when the tile is not mounted, so scrolling back later cannot steal focus.
        pendingFocus.current = null
        focusTile(id, false)
      })
    }
  }, [selectedId, onSelect, focusTile])

  /* ---- detail prefetch ---- */
  const queryClient = useQueryClient()
  const hover = useRef<{ id: number; timer: number } | null>(null)
  const prefetch = (id: number) => void queryClient.prefetchQuery(gameQuery(id, scope))
  const cancelHover = useCallback(() => {
    if (hover.current) window.clearTimeout(hover.current.timer)
    hover.current = null
  }, [])
  useEffect(() => {
    cancelHover()
    return cancelHover
  }, [cancelHover, scope])
  const hoverTile = (target: EventTarget | null) => {
    const id = Number(tileOf(target)?.dataset.gid)
    if (id && hover.current?.id === id) return
    cancelHover()
    if (id) hover.current = { id, timer: window.setTimeout(() => prefetch(id), HOVER_INTENT_MS) }
  }

  const onClick = (e: React.MouseEvent) => {
    const tile = tileOf(e.target)
    const id = Number(tile?.dataset.gid)
    if (!tile || !id) return
    setActiveId(id)
    if (id === selectedId) closeAndRestoreFocus()
    else onSelect(id)
  }

  // Esc closes the open detail unless a menu or popover owns the key.
  useEffect(() => {
    if (selectedId === null) return
    const onEsc = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || e.defaultPrevented) return
      if (document.querySelector('[role="menu"], [data-radix-popper-content-wrapper]')) return
      e.preventDefault()
      closeAndRestoreFocus()
    }
    document.addEventListener('keydown', onEsc)
    return () => document.removeEventListener('keydown', onEsc)
  }, [selectedId, closeAndRestoreFocus])

  // Bring a newly opened detail into view once it has been measured. The timer reads the
  // latest layout (columns, panel position) rather than the one from when it was scheduled.
  const latest = useRef({ panelItemIndex, scrollTo: virtualizer.scrollToIndex })
  useLayoutEffect(() => {
    latest.current = { panelItemIndex, scrollTo: virtualizer.scrollToIndex }
  })
  useEffect(() => {
    if (selectedId === null) return
    const timer = window.setTimeout(() => {
      const { panelItemIndex: idx, scrollTo } = latest.current
      if (idx >= 0) scrollTo(idx, { align: 'auto' })
    }, 120)
    return () => window.clearTimeout(timer)
  }, [selectedId])

  if (games.length === 0 && selectedId === null) {
    return (
      <div className="empty" role="status">
        <b>{t('grid.emptyTitle')}</b>
        {t('grid.emptyHint')}
      </div>
    )
  }

  const nx = (startIndex: number) =>
    list ? 40 : (selectedIndex - startIndex) * (tileW + m.gap) + tileW / 2 - 10

  return (
    <div
      className="wall"
      ref={wallRef}
      role="group"
      aria-label={t('grid.label')}
      style={{ height: virtualizer.getTotalSize() }}
      onKeyDown={onKeyDown}
      onClick={onClick}
      onMouseOver={(e) => {
        const tile = tileOf(e.target)
        if (tile) moveCursor(tile)
      }}
      onFocus={(e) => {
        const tile = tileOf(e.target)
        if (!tile) return
        moveCursor(tile)
        hoverTile(tile)
      }}
      onPointerDown={(e) => {
        const id = Number(tileOf(e.target)?.dataset.gid)
        if (e.pointerType !== 'touch' && id && e.button === 0) prefetch(id)
      }}
      onPointerOver={(e) => hoverTile(e.target)}
      onPointerLeave={cancelHover}
      onMouseLeave={() => {
        const focused = tileOf(document.activeElement)
        if (focused && wallRef.current?.contains(focused)) moveCursor(focused)
        else hideCursor()
      }}
      onBlur={(e) => {
        if (!wallRef.current?.contains(e.relatedTarget)) hideCursor()
      }}
    >
      {virtualItems.map((vi) => {
        const item = items[vi.index]
        if (!item) return null
        const style = { transform: `translateY(${vi.start - virtualizer.options.scrollMargin}px)` }
        if (item.kind === 'panel') {
          const startIndex = selectedIndex >= 0 ? Math.floor(selectedIndex / cols) * cols : 0
          return (
            <div key={vi.key} className="vrow panel-row" style={style} ref={virtualizer.measureElement} data-index={vi.index}>
              <PanelHost
                id={selectedId}
                still={animatedId === selectedId}
                onMounted={() => setAnimatedId(selectedId)}
                anchored={item.anchored}
                nx={item.anchored ? nx(startIndex) : 0}
                game={games.find((g) => g.id === selectedId) ?? null}
                scope={scope}
                me={me}
                members={members}
                onClose={closeAndRestoreFocus}
              />
            </div>
          )
        }
        return (
          <div
            key={vi.key}
            className={list ? 'vrow list-row' : 'vrow tile-row'}
            style={list ? style : { ...style, ...cssVars({ '--cols': cols }) }}
            ref={virtualizer.measureElement}
            data-index={vi.index}
          >
            {games.slice(item.start, item.end).map((g) =>
              list ? (
                <GameRow key={g.id} game={g} members={members} selected={g.id === selectedId} tabbable={g.id === tabbableId} panelId={PANEL_ID} />
              ) : (
                <GameCard key={g.id} game={g} members={members} group={group} selected={g.id === selectedId} tabbable={g.id === tabbableId} panelId={PANEL_ID} />
              ),
            )}
          </div>
        )
      })}
      <div className="cursor" ref={cursorRef} aria-hidden="true" />
    </div>
  )
}

type PanelHostProps = {
  id: number | null
  game: GameCardData | null
  still: boolean
  anchored: boolean
  nx: number
  scope: string
  me: User
  members: ReadonlyMap<number, Member>
  onClose: () => void
  onMounted: () => void
}

function PanelHost({ id, game, still, anchored, nx, scope, me, members, onClose, onMounted }: PanelHostProps) {
  useEffect(() => {
    onMounted()
    // Run once per mounted panel.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id])
  if (id === null) return null
  return (
    <GameDetail
      panelId={PANEL_ID}
      gameId={id}
      card={game}
      scope={scope}
      me={me}
      members={members}
      still={still}
      arrowX={anchored ? nx : null}
      onClose={onClose}
    />
  )
}

/** Document-relative offset of the wall, kept current as the content above it changes. */
function useWallOffset(ref: React.RefObject<HTMLElement | null>): number {
  const [offset, setOffset] = useState(0)
  useLayoutEffect(() => {
    const measure = () => {
      const el = ref.current
      if (!el) return
      const top = Math.round(el.getBoundingClientRect().top + window.scrollY)
      setOffset((prev) => (prev === top ? prev : top))
    }
    measure()
    const ro = new ResizeObserver(measure)
    ro.observe(document.body)
    window.addEventListener('resize', measure)
    return () => {
      ro.disconnect()
      window.removeEventListener('resize', measure)
    }
  }, [ref])
  return offset
}
