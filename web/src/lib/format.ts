import type { TFunction } from 'i18next'

export function formatPlaytime(minutes: number | null, t: TFunction, locale: string): string | null {
  if (minutes == null) return null
  if (minutes < 60) return t('time.minutes', { count: minutes })
  const hours = Math.round(minutes / 60)
  return t('time.hours', { count: hours, formatted: hours.toLocaleString(locale) })
}

/** A completion time: minutes under an hour, half hours under ten, whole hours above. */
export function formatDuration(seconds: number, t: TFunction, locale: string): string {
  const minutes = Math.max(1, Math.round(seconds / 60))
  if (minutes < 60) return t('time.minutes', { count: minutes })
  const exact = seconds / 3600
  const hours = exact < 10 ? Math.round(exact * 2) / 2 : Math.round(exact)
  return t('time.hours', { count: hours, formatted: hours.toLocaleString(locale) })
}

/** Calendar date, e.g. "Mar 4, 2026". */
export function formatDate(iso: string | null, locale: string): string {
  if (!iso) return '—'
  return new Intl.DateTimeFormat(locale, { dateStyle: 'medium' }).format(new Date(iso))
}

/** Date and time, used for tooltips on relative times. */
export function formatDateTime(iso: string | null, locale: string): string {
  if (!iso) return '—'
  return new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(iso))
}

/** "4:32" for a number of milliseconds. */
export function formatCountdown(ms: number): string {
  const total = Math.max(0, Math.ceil(ms / 1000))
  const m = Math.floor(total / 60)
  const s = total % 60
  return `${m}:${String(s).padStart(2, '0')}`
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
