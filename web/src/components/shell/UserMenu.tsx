import { Link } from '@tanstack/react-router'
import { LogOut, Settings, ShieldCheck, Users } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from '@tanstack/react-router'
import { useLogout } from '@/api/queries'
import type { Locale, Theme, User } from '@/api/types'
import { Avatar } from '@/components/member/Avatar'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { supportedLanguages } from '@/i18n'
import { usePreferences } from '@/lib/preferences'
import { useTheme } from '@/lib/theme'

type Props = { user: User; children: React.ReactNode; className?: string }

/** Avatar menu: language, theme and sign out. The trigger is passed as children. */
export function UserMenu({ user, children, className }: Props) {
  const { t, i18n } = useTranslation()
  const [theme] = useTheme()
  const prefs = usePreferences()
  const logout = useLogout()
  const navigate = useNavigate()

  return (
    <DropdownMenu>
      <DropdownMenuTrigger className={className} aria-label={t('user.menu', { name: user.displayName })}>
        {children}
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" side="right" sideOffset={12} collisionPadding={12}>
        <div className="menu-head">
          <Avatar name={user.displayName} hue={user.avatarHue} size={36} decorative />
          <span>
            <b>{user.displayName}</b>
            <small>@{user.username}</small>
          </span>
        </div>
        <DropdownMenuSeparator />
        <DropdownMenuItem asChild>
          <Link to="/settings">
            <Settings aria-hidden="true" />
            {t('menu.settings')}
          </Link>
        </DropdownMenuItem>
        <DropdownMenuItem asChild>
          <Link to="/groups">
            <Users aria-hidden="true" />
            {t('menu.groups')}
          </Link>
        </DropdownMenuItem>
        {user.role === 'admin' && (
          <DropdownMenuItem asChild>
            <Link to="/admin">
              <ShieldCheck aria-hidden="true" />
              {t('menu.admin')}
            </Link>
          </DropdownMenuItem>
        )}
        <DropdownMenuSeparator />
        <DropdownMenuLabel>{t('language.label')}</DropdownMenuLabel>
        <DropdownMenuRadioGroup
          value={i18n.resolvedLanguage}
          onValueChange={(lng) => prefs.setLocale(lng as Locale)}
        >
          {supportedLanguages.map((lng) => (
            <DropdownMenuRadioItem key={lng} value={lng}>
              {t(`language.${lng}`)}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
        <DropdownMenuSeparator />
        <DropdownMenuLabel>{t('theme.label')}</DropdownMenuLabel>
        <DropdownMenuRadioGroup value={theme} onValueChange={(v) => prefs.setTheme(v as Theme)}>
          <DropdownMenuRadioItem value="light">{t('theme.light')}</DropdownMenuRadioItem>
          <DropdownMenuRadioItem value="dark">{t('theme.dark')}</DropdownMenuRadioItem>
          <DropdownMenuRadioItem value="system">{t('theme.system')}</DropdownMenuRadioItem>
        </DropdownMenuRadioGroup>
        <DropdownMenuSeparator />
        <DropdownMenuItem
          onSelect={() =>
            logout.mutate(undefined, { onSettled: () => void navigate({ to: '/login' }) })
          }
        >
          <LogOut aria-hidden="true" />
          {t('user.logout')}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
