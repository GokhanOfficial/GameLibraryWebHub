// The mock's version of the server-side library listing (internal/library/page.go).
import type {
  GameCard,
  LibraryGamesParams,
  LibraryPageData,
  LibrarySummary,
  OwnershipCounts,
} from '../types'
import { STORES } from '../types'

/** Folds case and accents so "ı"/"i" and "é"/"e" match in searches. */
function fold(s: string): string {
  return s
    .toLocaleLowerCase('tr')
    .replace(/ı/g, 'i')
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
}

export function libraryPage(
  summary: LibrarySummary,
  games: GameCard[],
  params: LibraryGamesParams,
  limit: number,
  offset: number,
): LibraryPageData {
  const group = summary.kind === 'group'
  const everyone = (g: GameCard) => g.owners.length >= summary.members.length
  const base = params.hideObscure ? games.filter((g) => !g.obscure) : games

  const counts: OwnershipCounts = { all: base.length, mine: 0, missing: 0, everyone: 0 }
  for (const g of base) {
    if (g.mine) counts.mine++
    else counts.missing++
    if (everyone(g)) counts.everyone++
  }

  const needle = fold(params.q.trim())
  const matched = base.filter((g) => {
    if (needle && ![g.title, g.sortTitle, ...g.genres].some((s) => fold(s).includes(needle))) return false
    if (group) {
      if (params.own === 'mine' && !g.mine) return false
      if (params.own === 'missing' && g.mine) return false
      if (params.own === 'everyone' && !everyone(g)) return false
      if (params.owners.length && !g.owners.some((o) => params.owners.includes(o.userId))) return false
    }
    return !params.stores.length || g.owners.some((o) => o.stores.some((s) => params.stores.includes(s)))
  })

  const collator = new Intl.Collator(params.locale, { sensitivity: 'base', numeric: true })
  const value = (g: GameCard) => {
    if (params.sort === 'recent') return g.lastPlayedAt ? Date.parse(g.lastPlayedAt) : 0
    if (params.sort === 'playtime') return g.playtimeMinutes ?? -1
    return 0
  }
  matched.sort((a, b) => value(b) - value(a) || collator.compare(a.sortTitle, b.sortTitle) || a.id - b.id)

  const end = Math.min(offset + limit, matched.length)
  const hasMore = end < matched.length
  return {
    summary,
    counts,
    presentStores: STORES.filter((s) => base.some((g) => g.owners.some((o) => o.stores.includes(s)))),
    obscureCount: games.filter((g) => g.obscure).length,
    total: base.length,
    filteredTotal: matched.length,
    games: matched.slice(offset, end),
    offset,
    limit,
    hasMore,
    nextOffset: hasMore ? end : null,
  }
}
