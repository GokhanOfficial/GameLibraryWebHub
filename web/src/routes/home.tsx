import { useTranslation } from 'react-i18next'

export function HomePage() {
  const { t } = useTranslation()
  return (
    <section className="space-y-2">
      <h1 className="text-3xl font-semibold tracking-tight">{t('app.name')}</h1>
      <p className="text-muted-foreground">{t('app.tagline')}</p>
      <p className="text-sm text-muted-foreground">{t('home.placeholder')}</p>
    </section>
  )
}
