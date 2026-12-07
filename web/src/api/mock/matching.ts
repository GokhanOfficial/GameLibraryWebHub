// Mock routes for the admin matching screen: searchable canonical games with their store products,
// merge and split. State lives in memory for the session. Fixtures are invented.
import type { AdminGame, AdminProduct, MatchSource, Store } from '../types'
import { MOCK_GAMES } from './fixtures'
import { fail, notFound, type Route } from './http'

const CDN = 'https://shared.steamstatic.com/store_item_assets/steam/apps'
const MAX_SOURCES = 50

type Entry = { game: AdminGame }

const product = (
  id: number,
  store: Store,
  storeProductId: string,
  title: string,
  matchSource: MatchSource | null,
  locked = false,
): AdminProduct => ({ id, store, storeProductId, title, matchSource, locked })

function seed(): AdminGame[] {
  let productId = 1
  const out: AdminGame[] = []
  MOCK_GAMES.slice(0, 18).forEach((g, i) => {
    const stores = [...new Set(g.own.map(([, s]) => s))]
    out.push({
      id: g.id,
      title: g.title,
      igdbId: 1000 + i * 37,
      metadataSource: 'igdb',
      coverUrl: g.art ? `${CDN}/${g.id}/library_600x900.jpg` : null,
      products: stores.map((s) =>
        product(productId++, s, s === 'steam' ? String(g.id) : `${s}-${g.id}`, g.title, i % 5 === 3 ? 'title' : 'igdb'),
      ),
    })
  })
  // Typical matching problems to try the screen on: a duplicate that IGDB does not know,
  // a game the stores know under two names, and a wrongly merged edition.
  out.push(
    {
      id: 900_001,
      title: 'Hades II (Early Access)',
      igdbId: null,
      metadataSource: 'store',
      coverUrl: null,
      products: [product(productId++, 'epic', 'ns:hades2', 'Hades II (Early Access)', 'new')],
    },
    {
      id: 900_002,
      title: 'Hades 2',
      igdbId: 4242,
      metadataSource: 'igdb',
      coverUrl: null,
      products: [product(productId++, 'steam', '1145350', 'Hades 2', 'igdb')],
    },
    {
      id: 900_003,
      title: 'Disco Elysium',
      igdbId: 5151,
      metadataSource: 'igdb',
      coverUrl: null,
      products: [
        product(productId++, 'steam', '632470', 'Disco Elysium', 'igdb'),
        product(productId++, 'gog', '1565055', 'Disco Elysium - The Final Cut', 'manual', true),
        product(productId++, 'amazon', 'amzn1.adg.product.example-0001', 'Disco Elysium Soundtrack', 'title'),
      ],
    },
  )
  return out
}

export function matchingRoutes(): Route[] {
  const entries: Entry[] = seed().map((game) => ({ game }))
  let gameSeq = 1_000_000

  const find = (id: number) => entries.find((e) => e.game.id === id)
  const sorted = () => [...entries].sort((a, b) => a.game.title.localeCompare(b.game.title))
  const copy = (g: AdminGame): AdminGame => structuredClone(g)

  return [
    [
      'GET',
      /^\/admin\/games$/,
      ({ query }) => {
        const q = (query.get('q') ?? '').trim().toLowerCase()
        const limitRaw = query.get('limit')
        const limit = limitRaw === null ? 30 : Number(limitRaw)
        if (!Number.isInteger(limit) || limit < 1 || limit > 100) return fail(400, 'limit_invalid', 'The limit must be between 1 and 100.')
        const hits = sorted()
          .map((e) => e.game)
          .filter(
            (g) =>
              q === '' ||
              g.title.toLowerCase().includes(q) ||
              String(g.id) === q ||
              g.products.some((p) => p.title.toLowerCase().includes(q)),
          )
          .slice(0, limit)
        return { json: { games: hits.map(copy) } }
      },
    ],
    [
      'POST',
      /^\/admin\/games\/merge$/,
      ({ body }) => {
        const targetId = Number(body.targetId)
        const raw = Array.isArray(body.sourceIds) ? (body.sourceIds as unknown[]) : []
        const sourceIds = [...new Set(raw.map(Number))]
        if (sourceIds.length === 0 || sourceIds.length > MAX_SOURCES || sourceIds.includes(targetId)) {
          return fail(400, 'merge_invalid', 'Choose between 1 and 50 games to merge into the target.')
        }
        const target = find(targetId)
        const sources = sourceIds.map(find)
        if (!target || sources.some((s) => !s)) return notFound()
        for (const s of sources) {
          if (!s) continue
          for (const p of s.game.products) {
            p.matchSource = 'manual'
            p.locked = true
            target.game.products.push(p)
          }
          if (target.game.igdbId === null && s.game.igdbId !== null) target.game.igdbId = s.game.igdbId
          entries.splice(entries.indexOf(s), 1)
        }
        return { json: { game: copy(target.game) } }
      },
    ],
    [
      'POST',
      /^\/admin\/products\/(\d+)\/split$/,
      ({ params }) => {
        const pid = Number(params[0])
        const owner = entries.find((e) => e.game.products.some((p) => p.id === pid))
        const prod = owner?.game.products.find((p) => p.id === pid)
        if (!owner || !prod) return notFound()
        prod.matchSource = 'manual'
        prod.locked = true
        if (owner.game.products.length === 1) return { json: { game: copy(owner.game), previous: null } }
        owner.game.products = owner.game.products.filter((p) => p.id !== pid)
        const fresh: AdminGame = {
          id: ++gameSeq,
          title: prod.title,
          igdbId: null,
          metadataSource: 'store',
          coverUrl: null,
          products: [prod],
        }
        entries.push({ game: fresh })
        return { json: { game: copy(fresh), previous: copy(owner.game) } }
      },
    ],
  ]
}
