import { useTranslation } from 'react-i18next'
import type { Member, RecentPlay } from '@/api/types'
import { GameArt } from '@/components/game/GameArt'
import { Avatar } from '@/components/member/Avatar'
import { formatAgo } from '@/lib/format'

type Props = {
  plays: RecentPlay[]
  members: ReadonlyMap<number, Member>
  group: boolean
  onOpen: (gameId: number) => void
}

/** "Recently played" strip of landscape art. */
export function RecentStrip({ plays, members, group, onOpen }: Props) {
  const { t, i18n } = useTranslation()
  const locale = i18n.resolvedLanguage ?? 'en'
  if (plays.length === 0) return null
  return (
    <section aria-labelledby="recent-title">
      <div className="sec">
        <h2 id="recent-title">{t('recent.title')}</h2>
        <span>{group ? t('recent.group') : t('recent.mine')}</span>
      </div>
      <div className="strip">
        {plays.map((p) => {
          const who = members.get(p.userId)
          return (
            <button key={`${p.gameId}-${p.userId}`} type="button" className="rp" onClick={() => onOpen(p.gameId)}>
              <GameArt gameId={p.gameId} title={p.title} kind="hero" sources={[p.heroUrl]} />
              <span className="cap-l">
                {who && <Avatar name={who.displayName} hue={who.avatarHue} size={22} decorative />}
                <b>{p.title}</b>
                <em>{formatAgo(p.lastPlayedAt, t, locale)}</em>
              </span>
            </button>
          )
        })}
      </div>
    </section>
  )
}
