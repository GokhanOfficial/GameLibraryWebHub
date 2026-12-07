import { useEffect } from 'react'
import { useUpdateMe } from '@/api/queries'
import type { Locale, Theme, User } from '@/api/types'
import i18n from '@/i18n'
import { setTheme } from '@/lib/theme'

/** Applies the signed-in user's saved theme and language once per session/user. */
export function useApplyUserPreferences(user: User) {
  useEffect(() => {
    setTheme(user.theme)
    if (user.locale) void i18n.changeLanguage(user.locale)
    // Only when the account changes; later edits go through usePreferences.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [user.id])
}

/** Setters that apply a preference locally and save it to the profile. */
export function usePreferences() {
  const update = useUpdateMe()
  return {
    setTheme: (theme: Theme) => {
      setTheme(theme)
      update.mutate({ theme })
    },
    setLocale: (locale: Locale) => {
      void i18n.changeLanguage(locale)
      update.mutate({ locale })
    },
  }
}
