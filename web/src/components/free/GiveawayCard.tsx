import { ArrowUpRight, Check, ChevronDown, Clock } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { Giveaway, GiveawayGame, GiveawayOwner } from '@/api/types'
import { GameArt } from '@/components/game/GameArt'
import { Avatar } from '@/components/member/Avatar'
import { StoreGlyph } from '@/components/store/StoreGlyph'
import {
  displayTitle,
  isOwned,
  otherOwners,
  redeemElsewhere,
  shopLabel,
  shopWording,
  timeLeft,
} from '@/lib/giveaways'
import { trLocative } from '@/lib/turkish'
import { ShopGlyph } from './ShopGlyph'

type Props = {
  giveaway: Giveaway
  meId: number
  /** Whether the owner scope is a group (wording of "nobody has it"). */
  group: boolean
  /** The owners shown still belong to the previous scope. */
  ownersPending: boolean
  now: number
  onClaim: (giveaway: Giveaway) => void
}

/** One giveaway: banner with time left and shop, ownership and the claim link. */
export function GiveawayCard({ giveaway, meId, group, ownersPending, now, onClaim }: Props) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const listId = useId()
  const { games, shop } = giveaway
  const title = displayTitle(giveaway)
  const owned = isOwned(giveaway)
  const bundle = games.length > 1
  const left = timeLeft(giveaway.expiresAt, now)

  const cta = owned
    ? t('free.owned')
    : shop
      ? t(`free.claim.${shopWording(shop)}`, { shop: shop.name })
      : t('free.claim.none')

  const first = games[0]
  const meta = [
    bundle ? t('free.type.package') : first?.type ? t(`free.type.${first.type}`, { defaultValue: '' }) : '',
    bundle ? t('free.items', { count: games.length }) : '',
    games.length > 0 && games.every((g) => g.drmFree) ? t('free.drmFree') : '',
  ]
    .filter(Boolean)
    .join(' · ')
  const redeem = redeemElsewhere(giveaway)
  const prime = giveaway.requires === 'prime'

  return (
    <article className={owned ? 'gcard owned' : 'gcard'}>
      <div className="gart">
        <GameArt
          gameId={first?.gameId ?? giveaway.id}
          title={title}
          kind="hero"
          sources={[...games.map((g) => g.banner), ...games.map((g) => g.boxart)]}
        />
        {left && (
          <span className={left.soon ? 'gleft soon' : 'gleft'}>
            <Clock size={11} strokeWidth={2.6} aria-hidden="true" />
            {t(`free.left.${left.unit}`, { count: left.count })}
          </span>
        )}
        {shop && (
          <span className="gshop">
            <ShopGlyph shop={shop} />
            <span>{shopLabel(t, shop)}</span>
          </span>
        )}
      </div>
      <div className="gbody">
        <div>
          <h2 className="gtitle" title={title}>
            {title}
          </h2>
          {(meta || redeem || prime) && (
            <p className="gmeta">
              {meta}
              {meta && redeem && ' · '}
              {redeem && (
                <span className="gredeem">
                  <StoreGlyph store={redeem} size={12} decorative />
                  {t(`free.redeem.${redeem}`)}
                </span>
              )}{' '}
              {prime && <span className="greq">{t('free.requires.prime')}</span>}
            </p>
          )}
        </div>
        <Ownership giveaway={giveaway} meId={meId} group={group} pending={ownersPending} />
        <div className="gacts">
          {/* The URL is used exactly as received (IsThereAnyDeal's terms). */}
          <a
            className={owned ? 'gcta ghost' : 'gcta'}
            href={giveaway.url}
            target="_blank"
            rel="noopener noreferrer"
            aria-label={t('free.ctaLabel', { label: cta, title })}
            onClick={() => !owned && onClaim(giveaway)}
            onAuxClick={(e) => e.button === 1 && !owned && onClaim(giveaway)}
          >
            <span>{cta}</span>
            {!owned && <ArrowUpRight size={14} strokeWidth={2.4} aria-hidden="true" />}
          </a>
          {bundle && (
            <button type="button" className="gmore" aria-expanded={open} aria-controls={listId} onClick={() => setOpen((v) => !v)}>
              {t('free.contents')}
              <ChevronDown size={13} strokeWidth={2.4} aria-hidden="true" />
            </button>
          )}
        </div>
        {bundle && (
          <ul className="gitems" id={listId} hidden={!open}>
            {games.map((g, i) => (
              // Only ITAD items carry an id; the list never reorders.
              <Item key={g.itadId ?? `${i}-${g.title}`} game={g} meId={meId} group={group} pending={ownersPending} />
            ))}
          </ul>
        )}
      </div>
    </article>
  )
}

function Avatars({ owners }: { owners: GiveawayOwner[] }) {
  const shown = owners.slice(0, 3)
  const rest = owners.length - shown.length
  return (
    <span className="stack" aria-hidden="true">
      {shown.map((o) => (
        <Avatar key={o.userId} name={o.displayName} hue={o.avatarHue} size={22} decorative />
      ))}
      {rest > 0 && <span className="av rest">+{rest}</span>}
    </span>
  )
}

/** "Ayşe ve Mert'te var" / "Ayşe and Mert own it". */
function useOwnersText() {
  const { t, i18n } = useTranslation()
  return (owners: GiveawayOwner[]): string => {
    const [a = '', b = ''] = owners.map((o) => o.displayName)
    // The suffix follows the last word of the phrase; "kişide daha" already carries its own.
    const suffix = owners.length <= 2 ? trLocative(owners.length === 1 ? a : b) : null
    if (owners.length <= 2 && !suffix && i18n.resolvedLanguage === 'tr') {
      return t('free.own.plain', { names: owners.map((o) => o.displayName).join(', ') })
    }
    if (owners.length === 1) return t('free.own.one', { name: a, suffix })
    if (owners.length === 2) return t('free.own.two', { first: a, second: b, suffix })
    return t('free.own.more', { first: a, second: b, count: owners.length - 2 })
  }
}

function Ownership({ giveaway, meId, group, pending }: { giveaway: Giveaway; meId: number; group: boolean; pending: boolean }) {
  const { t } = useTranslation()
  const ownersText = useOwnersText()
  const { games } = giveaway
  const mine = games.filter((g) => g.ownedByMe).length

  if (isOwned(giveaway)) {
    return (
      <p className="gown me">
        <Check size={15} strokeWidth={2.8} aria-hidden="true" />
        {t('free.own.mine')}
      </p>
    )
  }
  if (mine > 0) return <p className="gown">{t('free.own.partial', { owned: mine, total: games.length })}</p>
  if (pending) return <p className="gown skeleton" aria-hidden="true" />
  const owners = otherOwners(games, meId)
  if (owners.length === 0) return <p className="gown none">{group ? t('free.own.nobody') : t('free.own.none')}</p>
  return (
    <p className="gown">
      <Avatars owners={owners} />
      <span>{ownersText(owners)}</span>
    </p>
  )
}

function Item({ game, meId, group, pending }: { game: GiveawayGame; meId: number; group: boolean; pending: boolean }) {
  const { t } = useTranslation()
  const ownersText = useOwnersText()
  const owners = otherOwners([game], meId)
  return (
    <li>
      <span className="gi-title">{game.title}</span>
      {game.ownedByMe ? (
        <span className="gi-own me">
          <Check size={13} strokeWidth={2.8} aria-hidden="true" />
          {t('free.own.mine')}
        </span>
      ) : pending ? null : owners.length ? (
        <span className="gi-own" title={ownersText(owners)}>
          <Avatars owners={owners} />
          <span className="sr-only-v">{ownersText(owners)}</span>
        </span>
      ) : (
        <span className="gi-own">{group ? t('free.own.nobodyShort') : t('free.own.none')}</span>
      )}
    </li>
  )
}
