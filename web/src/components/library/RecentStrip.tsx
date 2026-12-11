import { useTranslation } from 'react-i18next'
import type { Member, RecentAddition } from '@/api/types'
import { GameArt } from '@/components/game/GameArt'
import { Avatar } from '@/components/member/Avatar'
import { formatAgo } from '@/lib/format'

type Props = {
  additions: RecentAddition[]
  members: ReadonlyMap<number, Member>
  group: boolean
  onOpen: (gameId: number) => void
}

/** "Recently added" strip of landscape art. */
export function RecentStrip({ additions, members, group, onOpen }: Props) {
  const { t, i18n } = useTranslation()
  const locale = i18n.resolvedLanguage ?? 'en'
  if (additions.length === 0) return null
  return (
    <section aria-labelledby="recent-title">
      <div className="sec">
        <h2 id="recent-title">{t('recent.title')}</h2>
        <span>{group ? t('recent.group') : t('recent.mine')}</span>
      </div>
      <div className="strip">
        {additions.map((item) => {
          const ids = item.userIds?.length ? item.userIds : [item.userId]
          const adders = ids.map((id) => members.get(id)).filter((m): m is Member => Boolean(m))
          const ago = formatAgo(item.addedAt, t, locale)
          const names = adders.map((m) => m.displayName).join(', ')
          const byline = group && adders.length > 0 ? `${names} · ${ago}` : ago
          const shown = adders.slice(0, 3)
          const rest = adders.length - shown.length
          return (
            <button key={item.gameId} type="button" className="rp" onClick={() => onOpen(item.gameId)}>
              <GameArt gameId={item.gameId} title={item.title} kind="hero" sources={[item.heroUrl, item.coverUrl]} />
              {/* In a group the adder's name gets its own line, so the title is not squeezed. */}
              <span className={group ? 'cap-l by' : 'cap-l'}>
                {shown.length > 0 && (
                  <span className="rp-avs" aria-hidden="true">
                    {shown.map((m) => (
                      <Avatar key={m.userId} name={m.displayName} hue={m.avatarHue} size={22} decorative />
                    ))}
                    {rest > 0 && <span className="av rest">+{rest}</span>}
                  </span>
                )}
                <b>{item.title}</b>
                <em title={byline}>{byline}</em>
              </span>
            </button>
          )
        })}
      </div>
    </section>
  )
}
