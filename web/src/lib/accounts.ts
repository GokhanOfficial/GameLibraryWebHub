import type { TFunction } from 'i18next'
import type { StoreAccount } from '@/api/types'

type HasStatus = Pick<StoreAccount, 'status' | 'statusCode'>

/** The i18n code that explains an account's state: the API's statusCode, else the coarse status. */
export function accountCode(a: HasStatus): string {
  if (a.status === 'ok') return 'ok'
  return a.statusCode ?? a.status
}

/** Short headline and longer explanation for an account that is not healthy. */
export function accountProblem(t: TFunction, a: HasStatus): { title: string; help: string } | null {
  if (a.status === 'ok') return null
  const code = accountCode(a)
  return {
    title: t(`accounts.codes.${code}.title`, { defaultValue: t(`accounts.status.${a.status}`) }),
    help: t(`accounts.codes.${code}.help`, { defaultValue: t(`accounts.codes.${a.status}.help`, { defaultValue: '' }) }),
  }
}

/** True when the account needs the user to do something. */
export function needsAction(a: HasStatus): boolean {
  return a.status !== 'ok'
}
