import type { GameCard, Member, Store } from '@/api/types'
import { STORES } from '@/api/types'
import type { OwnFilter, SortKey } from './search'

export type IndexedGame = {
  game: GameCard
  /** Lowercased, accent-folded title for search. */
  needle: string
  playedAt: number
}

/** Folds case and accents so "ı"/"i" and "é"/"e" match in searches. */
export function fold(s: string): string {
  return s
    .toLocaleLowerCase('tr')
    .replace(/ı/g, 'i')
    .normalize('NFD')
    .replace(/[̀-ͯ]/g, '')
}

export function indexGames(games: GameCard[]): IndexedGame[] {
  return games.map((game) => ({
    game,
    needle: fold(game.title),
    playedAt: game.lastPlayedAt ? Date.parse(game.lastPlayedAt) : 0,
  }))
}

export type Filters = {
  own: OwnFilter
  stores: Store[]
  owners: number[]
  q: string
  sort: SortKey
}

export type OwnershipCounts = Record<OwnFilter, number>

export function ownsEverything(game: GameCard, memberCount: number): boolean {
  return memberCount > 0 && game.owners.length >= memberCount
}

export function countOwnership(index: IndexedGame[], memberCount: number): OwnershipCounts {
  const counts: OwnershipCounts = { all: index.length, mine: 0, missing: 0, everyone: 0 }
  for (const { game } of index) {
    if (game.mine) counts.mine++
    else counts.missing++
    if (ownsEverything(game, memberCount)) counts.everyone++
  }
  return counts
}

export function storesPresent(index: IndexedGame[]): Store[] {
  const seen = new Set<Store>()
  for (const { game } of index) for (const o of game.owners) for (const s of o.stores) seen.add(s)
  return STORES.filter((s) => seen.has(s))
}

export function applyFilters(
  index: IndexedGame[],
  f: Filters,
  members: Member[],
  group: boolean,
  locale: string,
): GameCard[] {
  const needle = f.q ? fold(f.q) : ''
  const storeSet = f.stores.length ? new Set(f.stores) : null
  const ownerSet = group && f.owners.length ? new Set(f.owners) : null
  const memberCount = members.length

  const out = index.filter((it) => {
    const g = it.game
    if (needle && !it.needle.includes(needle)) return false
    if (group) {
      if (f.own === 'mine' && !g.mine) return false
      if (f.own === 'missing' && g.mine) return false
      if (f.own === 'everyone' && !ownsEverything(g, memberCount)) return false
    }
    if (ownerSet && !g.owners.some((o) => ownerSet.has(o.userId))) return false
    if (storeSet && !g.owners.some((o) => o.stores.some((s) => storeSet.has(s)))) return false
    return true
  })

  const collator = new Intl.Collator(locale, { sensitivity: 'base', numeric: true })
  const byTitle = (a: IndexedGame, b: IndexedGame) =>
    collator.compare(a.game.sortTitle, b.game.sortTitle)
  if (f.sort === 'recent') out.sort((a, b) => b.playedAt - a.playedAt || byTitle(a, b))
  else if (f.sort === 'playtime') {
    out.sort(
      (a, b) => (b.game.playtimeMinutes ?? -1) - (a.game.playtimeMinutes ?? -1) || byTitle(a, b),
    )
  } else out.sort(byTitle)
  return out.map((it) => it.game)
}

/** Stores that own a game anywhere in the library, in canonical order. */
export function storesOf(game: GameCard): Store[] {
  return STORES.filter((s) => game.owners.some((o) => o.stores.includes(s)))
}
