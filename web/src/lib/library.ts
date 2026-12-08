import type { GameCard, Store } from '@/api/types'
import { STORES } from '@/api/types'

/** Stores that own a game anywhere in the library, in canonical order. */
export function storesOf(game: GameCard): Store[] {
  return STORES.filter((s) => game.owners.some((o) => o.stores.includes(s)))
}
