import i18n from 'i18next'
import LanguageDetector from 'i18next-browser-languagedetector'
import { initReactI18next } from 'react-i18next'
import en from './locales/en.json'
import tr from './locales/tr.json'

export const supportedLanguages = ['en', 'tr'] as const
export type Language = (typeof supportedLanguages)[number]

void i18n
  .use(LanguageDetector)
  .use(initReactI18next)
  .init({
    resources: { en: { translation: en }, tr: { translation: tr } },
    supportedLngs: supportedLanguages,
    nonExplicitSupportedLngs: true, // en-US -> en, tr-TR -> tr
    load: 'languageOnly',
    fallbackLng: 'en',
    interpolation: { escapeValue: false }, // React already escapes
    detection: {
      order: ['localStorage', 'navigator'],
      caches: ['localStorage'],
      lookupLocalStorage: 'ggl.lang',
    },
  })

// Keep <html lang> in sync for accessibility and hyphenation.
function syncHtmlLang(lng: string) {
  document.documentElement.lang = lng
}
syncHtmlLang(i18n.resolvedLanguage ?? 'en')
i18n.on('languageChanged', syncHtmlLang)

export default i18n
