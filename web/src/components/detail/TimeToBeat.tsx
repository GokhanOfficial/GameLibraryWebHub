import { ExternalLink } from 'lucide-react'
import { useId } from 'react'
import { useTranslation } from 'react-i18next'
import type { GameDetail } from '@/api/types'
import { formatDuration } from '@/lib/format'
import { trPossessive } from '@/lib/turkish'

/** IGDB completion times, with the viewer's own progress when their playtime is known. */
export function TimeToBeat({ detail, locale }: { detail: GameDetail; locale: string }) {
  const { t } = useTranslation()
  const headingId = useId()
  const data = detail.timeToBeat
  if (!data) return null

  const stats = [
    { key: 'main', seconds: data.hastily },
    { key: 'extras', seconds: data.normally },
    { key: 'complete', seconds: data.completely },
  ] as const
  if (stats.every((s) => !s.seconds)) return null

  const minutes = detail.myPlaytimeMinutes ?? 0

  return (
    <section className="ttb" aria-labelledby={headingId}>
      <h3 id={headingId}>{t('detail.timeToBeat.title')}</h3>
      <dl>
        {stats.map((s) => (
          <div key={s.key}>
            <dt>{t(`detail.timeToBeat.${s.key}`)}</dt>
            {s.seconds ? (
              <dd>{formatDuration(s.seconds, t, locale)}</dd>
            ) : (
              <dd className="none">
                <span aria-hidden="true">—</span>
                <span className="sr-only">{t('detail.timeToBeat.noData')}</span>
              </dd>
            )}
          </div>
        ))}
      </dl>
      {minutes > 0 && <Progress seconds={minutes * 60} normally={data.normally} hastily={data.hastily} />}
      <p className="ttb-foot">
        <span>
          {t('detail.timeToBeat.players', { count: data.count, formatted: data.count.toLocaleString(locale) })}
          {data.count < 5 && ` · ${t('detail.timeToBeat.limited')}`}
        </span>
        <a
          href={`https://howlongtobeat.com/?q=${encodeURIComponent(detail.title)}`}
          target="_blank"
          rel="noopener noreferrer"
        >
          {t('detail.timeToBeat.searchHltb')}
          <ExternalLink size={12} aria-hidden="true" />
        </a>
      </p>
    </section>
  )
}

function Progress({
  seconds,
  normally,
  hastily,
}: {
  seconds: number
  normally: number | null
  hastily: number | null
}) {
  const { t } = useTranslation()
  const target = normally || hastily
  if (!target) return null

  // The wording names the time actually compared against.
  const kind = normally ? 'Extras' : 'Main'
  const past = seconds > target
  const percent = Math.max(1, Math.round((seconds / target) * 100))
  const text = past
    ? t(`detail.timeToBeat.past${kind}`)
    : t(`detail.timeToBeat.progress${kind}`, { percent, suffix: trPossessive(percent) })
  const value = Math.min(100, percent)

  return (
    <div className={past ? 'ttb-progress past' : 'ttb-progress'}>
      <div
        role="progressbar"
        aria-label={t('detail.timeToBeat.progressLabel')}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={value}
        aria-valuetext={text}
      >
        <span style={{ width: `${value}%` }} />
      </div>
      <p aria-hidden="true">{text}</p>
    </div>
  )
}
