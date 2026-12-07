import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { AuthCard } from './AuthCard'

export function NotFound() {
  const { t } = useTranslation()
  return (
    <AuthCard title={t('notFound.title')} lead={t('notFound.lead')}>
      <div className="auth-actions">
        <Button asChild size="lg">
          <Link to="/">{t('notFound.home')}</Link>
        </Button>
      </div>
    </AuthCard>
  )
}
