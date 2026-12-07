import type { Store } from '@/api/types'
import { STORES } from '@/api/types'

export type OwnFilter = 'all' | 'mine' | 'missing' | 'everyone'
export type SortKey = 'title' | 'recent' | 'playtime'
export type ViewMode = 'grid' | 'list'

/** Library filter state, mirrored in the URL. Defaults are omitted from the URL. */
export type LibrarySearch = {
  own?: Exclude<OwnFilter, 'all'>
  stores?: Store[]
  owners?: number[]
  q?: string
  sort?: Exclude<SortKey, 'title'>
  view?: 'list'
  game?: number
}

const isStore = (v: string): v is Store => (STORES as readonly string[]).includes(v)

function list(v: unknown): string[] {
  if (Array.isArray(v)) return v.map(String)
  if (typeof v === 'string' && v) return v.split(',')
  if (typeof v === 'number') return [String(v)]
  return []
}

/** Router `validateSearch`: tolerant of hand-edited URLs, never throws. */
export function validateLibrarySearch(raw: Record<string, unknown>): LibrarySearch {
  const out: LibrarySearch = {}
  if (raw.own === 'mine' || raw.own === 'missing' || raw.own === 'everyone') out.own = raw.own
  const stores = list(raw.stores).filter(isStore)
  if (stores.length) out.stores = stores
  const owners = list(raw.owners)
    .map(Number)
    .filter((n) => Number.isInteger(n) && n > 0)
  if (owners.length) out.owners = owners
  const q = typeof raw.q === 'string' || typeof raw.q === 'number' ? String(raw.q).trim() : ''
  if (q) out.q = q
  if (raw.sort === 'recent' || raw.sort === 'playtime') out.sort = raw.sort
  if (raw.view === 'list') out.view = 'list'
  const game = Number(raw.game)
  if (Number.isInteger(game) && game > 0) out.game = game
  return out
}

/** Flat `k=v` query strings; arrays are comma separated (no JSON in URLs). */
export function parseSearch(search: string): Record<string, unknown> {
  const out: Record<string, unknown> = {}
  new URLSearchParams(search).forEach((value, key) => {
    out[key] = value
  })
  return out
}

export function stringifySearch(search: Record<string, unknown>): string {
  const params = new URLSearchParams()
  for (const [key, value] of Object.entries(search)) {
    if (value === undefined || value === null || value === '') continue
    if (Array.isArray(value)) {
      if (value.length) params.set(key, value.join(','))
    } else {
      params.set(key, String(value))
    }
  }
  const s = params.toString()
  return s ? `?${s}` : ''
}
