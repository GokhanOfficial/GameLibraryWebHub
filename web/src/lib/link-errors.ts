import type { TFunction } from 'i18next'
import { ApiError } from '@/api/client'
import type { Store } from '@/api/types'

/**
 * Friendly text for a failed link step. `hint` is the paste hint key, which
 * lets "invalid_input" say exactly what to copy for that store.
 */
export function linkMessage(t: TFunction, error: unknown, store: Store, hint?: string): string {
  if (!(error instanceof ApiError)) return t('errors.network')
  return linkCodeMessage(t, error.code, store, hint, error.message)
}

/** Same mapping for a bare code, used by the `?error=<code>` return from Steam. */
export function linkCodeMessage(t: TFunction, code: string, store: Store, hint?: string, fallback?: string): string {
  switch (code) {
    case 'invalid_input':
      return hint ? t(`accounts.link.hint.${hint}.invalid`) : t('accounts.link.errors.invalid_input')
    case 'account_linked_elsewhere':
      return t('accounts.link.errors.account_linked_elsewhere', { store: t(`store.${store}.name`) })
    default:
      return t(`accounts.link.errors.${code}`, {
        defaultValue: t(`errors.${code}`, { defaultValue: fallback || t('accounts.link.errors.generic') }),
      })
  }
}
