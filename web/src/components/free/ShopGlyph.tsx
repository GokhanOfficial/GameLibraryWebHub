import type { GiveawayShop } from '@/api/types'
import { StoreGlyph } from '@/components/store/StoreGlyph'
import { knownStore } from '@/lib/giveaways'
import { initialOf } from '@/lib/members'

/** Coloured square with the store glyph, or the shop's initial for shops without one. */
export function ShopGlyph({ shop }: { shop: GiveawayShop }) {
  const store = knownStore(shop)
  return (
    <span className={`gbox ${store ?? 'other'}`} aria-hidden="true">
      {store ? <StoreGlyph store={store} size={12} decorative /> : initialOf(shop.name)}
    </span>
  )
}
