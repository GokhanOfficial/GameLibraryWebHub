import { ArrowRight } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import type { Store } from '@/api/types'
import { Mark } from '@/components/brand/Mark'
import { StoreGlyph } from '@/components/store/StoreGlyph'

// Simple "browser" mock-ups for the guided steps. Pure CSS/SVG, themed with the
// app tokens, and decorative: every step also explains itself in text.

const DOMAIN: Record<Store, string> = {
  steam: 'steamcommunity.com',
  epic: 'epicgames.com',
  gog: 'gog.com',
  amazon: 'amazon.com',
}

type FrameProps = { url: string; children: ReactNode; highlightUrl?: boolean; caption?: string }

function BrowserFrame({ url, children, highlightUrl = false, caption }: FrameProps) {
  return (
    <figure className="mock" aria-hidden="true">
      <div className="mock-bar">
        <span className="mock-dots">
          <i />
          <i />
          <i />
        </span>
        <span className={highlightUrl ? 'mock-url hl' : 'mock-url'}>{url}</span>
      </div>
      <div className="mock-body">{children}</div>
      {caption && <figcaption className="mock-call">{caption}</figcaption>}
    </figure>
  )
}

/** Step: the store's own sign-in page. */
export function MockSignIn({ store }: { store: Store }) {
  const { t } = useTranslation()
  return (
    <BrowserFrame url={`${DOMAIN[store]}/login`}>
      <div className="mock-signin">
        <span className="mock-logo">
          <StoreGlyph store={store} size={26} decorative />
        </span>
        <span className="mock-line w60" />
        <span className="mock-input" />
        <span className="mock-line w40" />
        <span className="mock-input" />
        <span className="mock-btn">{t('accounts.link.mock.signIn')}</span>
      </div>
    </BrowserFrame>
  )
}

/** Epic: the JSON page with the authorizationCode highlighted. */
export function MockEpicCode() {
  const { t } = useTranslation()
  return (
    <BrowserFrame url="epicgames.com/id/api/redirect" caption={t('accounts.link.mock.copyThis')}>
      <pre className="mock-code">
        <span className="dim">{'{'}</span>
        {'\n  '}
        <span className="dim">"redirectUrl"</span>: <span className="dim">"https://…"</span>,{'\n  '}
        <span className="dim">"authorizationCode"</span>: "<span className="hl">9f3c61…e1a7</span>",{'\n  '}
        <span className="dim">"sid"</span>: null{'\n'}
        <span className="dim">{'}'}</span>
      </pre>
    </BrowserFrame>
  )
}

/** GOG and Amazon: the address bar of the page you land on, highlighted. */
export function MockAddressBar({ store }: { store: 'gog' | 'amazon' }) {
  const { t } = useTranslation()
  const url =
    store === 'gog'
      ? 'embed.gog.com/on_login_success?origin=client&code=…'
      : 'amazon.com/?openid.assoc_handle=…&openid.oa2.authorization_code=…'
  return (
    <BrowserFrame url={url} highlightUrl caption={t('accounts.link.mock.copyAddress')}>
      <div className="mock-blank">
        {store === 'amazon' ? (
          <>
            <span className="mock-err">!</span>
            <span className="mock-line w50" />
            <span className="mock-line w30" />
          </>
        ) : (
          <span className="mock-line w20" />
        )}
      </div>
    </BrowserFrame>
  )
}

/** Paste step: what you copied goes into this window. */
export function MockPaste({ store }: { store: Store }) {
  const { t } = useTranslation()
  return (
    <figure className="mock flow" aria-hidden="true">
      <div className="flow-node">
        <StoreGlyph store={store} size={24} decorative />
        <span className="mock-chip">9f3c61…e1a7</span>
        <span>{t('accounts.link.mock.copied')}</span>
      </div>
      <ArrowRight className="flow-arrow" size={18} strokeWidth={2.2} />
      <div className="flow-node">
        <Mark size={28} />
        <span className="mock-chip field">…</span>
        <span>{t('accounts.link.mock.pasteHere')}</span>
      </div>
    </figure>
  )
}

/** Steam redirect: this app, then Steam, then back. */
export function MockSteamRedirect() {
  const { t } = useTranslation()
  return (
    <figure className="mock flow" aria-hidden="true">
      <div className="flow-node">
        <Mark size={30} />
        <span>GeekGameLibrary</span>
      </div>
      <ArrowRight className="flow-arrow" size={18} strokeWidth={2.2} />
      <div className="flow-node">
        <StoreGlyph store="steam" size={26} decorative />
        <span>{t('accounts.link.mock.steamSite')}</span>
      </div>
      <ArrowRight className="flow-arrow" size={18} strokeWidth={2.2} />
      <div className="flow-node">
        <Mark size={30} />
        <span>{t('accounts.link.mock.backHere')}</span>
      </div>
    </figure>
  )
}

/** Steam privacy settings with "Game details" set to Public. */
export function MockSteamPrivacy() {
  const { t } = useTranslation()
  return (
    <BrowserFrame url="steamcommunity.com/my/edit/settings">
      <div className="mock-settings">
        <span className="mock-line w40" />
        <div className="mock-row">
          <span>{t('accounts.steamHelp.mock.profile')}</span>
          <span className="mock-select">{t('accounts.steamHelp.mock.public')}</span>
        </div>
        <div className="mock-row hl-row">
          <span>{t('accounts.steamHelp.mock.gameDetails')}</span>
          <span className="mock-select hl">{t('accounts.steamHelp.mock.public')}</span>
        </div>
        <div className="mock-row">
          <span>{t('accounts.steamHelp.mock.friends')}</span>
          <span className="mock-select">{t('accounts.steamHelp.mock.friendsOnly')}</span>
        </div>
      </div>
    </BrowserFrame>
  )
}
