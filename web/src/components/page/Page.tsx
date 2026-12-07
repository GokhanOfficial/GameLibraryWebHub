import { Link } from '@tanstack/react-router'
import { ChevronLeft } from 'lucide-react'
import { useId, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { useMe } from '@/api/queries'
import { Mark } from '@/components/brand/Mark'
import { Avatar } from '@/components/member/Avatar'
import { UserMenu } from '@/components/shell/UserMenu'
import { useDocumentTitle } from '@/hooks/use-document-title'

type PageProps = {
  title: string
  lead?: ReactNode
  /** Link above the title, e.g. back to the group list. */
  back?: { to: '/groups' | '/accounts'; label: string }
  actions?: ReactNode
  /** Wider content column for tables. */
  wide?: boolean
  /** Replaces the page title in `document.title`. */
  documentTitle?: string
  children: ReactNode
}

/** Frame for the management pages: wordmark/profile bar (like the library), heading, content column. */
export function Page({ title, lead, back, actions, wide, documentTitle, children }: PageProps) {
  const { t } = useTranslation()
  const user = useMe().data?.user
  useDocumentTitle(documentTitle ?? title)
  return (
    <>
      <div className="bar simple">
        <Link className="word" to="/" aria-label={t('page.toLibrary')}>
          <Mark size={34} />
          <span>GeekGameLibrary</span>
        </Link>
        <span className="fill" />
        {user && (
          <UserMenu user={user} className="bar-user">
            <Avatar name={user.displayName} hue={user.avatarHue} size={44} decorative />
          </UserMenu>
        )}
      </div>
      <div className={wide ? 'page wide' : 'page'}>
        <header className="page-head">
          {back && (
            <Link to={back.to} className="back">
              <ChevronLeft size={16} strokeWidth={2.4} aria-hidden="true" />
              {back.label}
            </Link>
          )}
          <div className="page-title">
            <div>
              <h1>{title}</h1>
              {lead && <p className="page-lead">{lead}</p>}
            </div>
            {actions && <div className="page-actions">{actions}</div>}
          </div>
        </header>
        {children}
      </div>
    </>
  )
}

type SectionProps = {
  title: string
  lead?: ReactNode
  actions?: ReactNode
  /** Accent surface for the danger zone. */
  tone?: 'default' | 'danger'
  children: ReactNode
}

/** A titled surface within a page. */
export function Section({ title, lead, actions, tone = 'default', children }: SectionProps) {
  const id = useId()
  return (
    <section className={tone === 'danger' ? 'card danger' : 'card'} aria-labelledby={id}>
      <div className="card-head">
        <div>
          <h2 id={id}>{title}</h2>
          {lead && <p>{lead}</p>}
        </div>
        {actions && <div className="card-actions">{actions}</div>}
      </div>
      {children}
    </section>
  )
}

/** Loading / empty / error block used inside sections. */
export function Notice({ children, role }: { children: ReactNode; role?: 'alert' | 'status' }) {
  return (
    <div className="notice" role={role}>
      {children}
    </div>
  )
}
