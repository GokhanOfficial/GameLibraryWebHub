import { useEffect } from 'react'
import { useUpdateMe } from '@/api/queries'
import type { Locale, Theme, User } from '@/api/types'
import i18n, { supportedLanguages } from '@/i18n'
import { setTheme } from '@/lib/theme'

/** The first supported browser language, or English. */
function systemLanguage(): Locale {
  for (const lang of navigator.languages ?? [navigator.language]) {
    const short = lang.toLowerCase().split('-')[0]
    const match = supportedLanguages.find((l) => l === short)
    if (match) return match
  }
  return 'en'
}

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
    /** `null` follows the browser language. */
    setLocale: (locale: Locale | null) => {
      if (locale === null) {
        try {
          localStorage.removeItem('ggl.lang')
        } catch {
          // ignore: storage unavailable
        }
        void i18n.changeLanguage(systemLanguage())
      } else {
        void i18n.changeLanguage(locale)
      }
      update.mutate({ locale })
    },
  }
}
