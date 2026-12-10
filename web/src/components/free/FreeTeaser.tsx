import { Link } from '@tanstack/react-router'
import { ArrowRight, Gift, X } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useDefaultGiveawayScope, useGiveaways } from '@/api/giveaways'
import { useNow } from '@/hooks/use-now'
import { deadlinesOf, displayTitle, isActive, isMissing, shopWording, timeLeft } from '@/lib/giveaways'

const storageKey = (userId: number) => `ggl.free.dismissed.${userId}`

function readDismissed(userId: number): number[] {
  try {
    const value: unknown = JSON.parse(localStorage.getItem(storageKey(userId)) ?? '[]')
    return Array.isArray(value) ? value.filter((n): n is number => typeof n === 'number') : []
  } catch {
    return []
  }
}

/** Library card announcing unclaimed free games; dismissed until a new one appears. */
export function FreeTeaser({ userId }: { userId: number }) {
  const { t } = useTranslation()
  const data = useGiveaways(useDefaultGiveawayScope()).data
  const now = useNow(useMemo(() => deadlinesOf(data?.giveaways ?? []), [data]), 30_000)
  const [dismissed, setDismissed] = useState(() => readDismissed(userId))

  if (!data?.configured || data.unownedCount === 0) return null
  // Soonest expiry first, as the server sorts them.
  const unowned = data.giveaways.filter((g) => isMissing(g) && isActive(g, now))
  const next = unowned[0]
  if (!next || unowned.every((g) => dismissed.includes(g.id))) return null

  const dismiss = () => {
    const ids = unowned.map((g) => g.id)
    setDismissed(ids)
    try {
      localStorage.setItem(storageKey(userId), JSON.stringify(ids))
    } catch {
      // Storage unavailable: dismissed for this visit only.
    }
  }

  const left = timeLeft(next.expiresAt, now)
  const values = {
    title: displayTitle(next),
    at: next.shop ? t(`free.at.${shopWording(next.shop)}`, { shop: next.shop.name }) : '',
    within: left ? t(`free.within.${left.unit}`, { count: left.count }) : '',
  }
  const line = t(left ? 'free.teaser.ends' : 'free.teaser.noEnd', values).replace(/\s+/g, ' ')

  return (
    <aside className="teaser" aria-labelledby="teaser-title">
      <span className="ic" aria-hidden="true">
        <Gift size={18} strokeWidth={2.2} />
      </span>
      <div className="tt">
        <b id="teaser-title">{t('free.teaser.title', { count: unowned.length })}</b>
        <small>{line}</small>
      </div>
      <Link to="/free" search={{}} className="go">
        {t('free.teaser.seeAll')}
        <ArrowRight size={13} strokeWidth={2.6} aria-hidden="true" />
      </Link>
      <button type="button" className="x" aria-label={t('common.dismiss')} onClick={dismiss}>
        <X size={15} strokeWidth={2.4} aria-hidden="true" />
      </button>
    </aside>
  )
}
