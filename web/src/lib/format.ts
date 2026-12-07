import type { TFunction } from 'i18next'

export function formatPlaytime(minutes: number | null, t: TFunction, locale: string): string | null {
  if (minutes == null) return null
  if (minutes < 60) return t('time.minutes', { count: minutes })
  const hours = Math.round(minutes / 60)
  return t('time.hours', { count: hours, formatted: hours.toLocaleString(locale) })
}

/** Short relative time, e.g. "2 hours ago", "yesterday". */
export function formatAgo(
  iso: string | null,
  t: TFunction,
  locale: string,
  now = Date.now(),
): string {
  if (!iso) return '—'
  const hours = Math.max(0, (now - Date.parse(iso)) / 3_600_000)
  if (hours < 1) return t('time.justNow')
  const rtf = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' })
  if (hours < 24) return rtf.format(-Math.floor(hours), 'hour')
  const days = Math.round(hours / 24)
  if (days < 7) return rtf.format(-days, 'day')
  if (days < 30) return rtf.format(-Math.round(days / 7), 'week')
  if (days < 365) return rtf.format(-Math.round(days / 30), 'month')
  return rtf.format(-Math.round(days / 365), 'year')
}
