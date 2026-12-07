import type { TFunction } from 'i18next'
import { ApiError } from '@/api/client'

/**
 * User-facing text for a failed request. Known API codes have local copy in
 * `errors.<code>`; unknown codes fall back to the server's safe message.
 */
export function errorText(t: TFunction, err: unknown, extra?: Record<string, string>): string {
  if (err instanceof ApiError) {
    const scoped = extra?.[err.code]
    if (scoped) return scoped
    return t(`errors.${err.code}`, { defaultValue: err.message || t('errors.unknown') })
  }
  return t('errors.network')
}

/** Text for a failed manual sync: `429 sync_cooldown` is the per-account cooldown (D14). */
export function syncErrorText(t: TFunction, err: unknown): string {
  if (err instanceof ApiError && err.code === 'sync_cooldown') return t('errors.sync_cooldown')
  return errorText(t, err)
}
