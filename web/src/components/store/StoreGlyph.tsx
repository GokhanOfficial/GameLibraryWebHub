import { useTranslation } from 'react-i18next'
import type { Store } from '@/api/types'

// Original store glyphs (not official logos), from the Vitrin prototype.
const PATHS: Record<Store, React.ReactNode> = {
  steam: (
    <>
      <circle cx="10.6" cy="5.4" r="3.2" fill="none" stroke="currentColor" strokeWidth="1.6" />
      <circle cx="10.6" cy="5.4" r="1.1" />
      <path d="M8.2 7.8 5.6 10.4" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" />
      <circle cx="4.9" cy="11.1" r="2.3" />
    </>
  ),
  epic: (
    <>
      <path
        d="M3.2 1.8h9.6v9.9L8 14.4l-4.8-2.7z"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.5"
        strokeLinejoin="round"
      />
      <path
        d="M6.2 4.6h3.8M6.2 7.3h3M6.2 10h3.8M6.2 4.6V10"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.4"
        strokeLinecap="round"
      />
    </>
  ),
  gog: (
    <>
      <rect x="1.8" y="1.8" width="12.4" height="12.4" rx="3.2" fill="none" stroke="currentColor" strokeWidth="1.5" />
      <circle cx="8" cy="7.1" r="2.1" fill="none" stroke="currentColor" strokeWidth="1.5" />
      <path
        d="M10.1 7.1v2.5a2.1 2.1 0 0 1-3.8 1.2"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.5"
        strokeLinecap="round"
      />
    </>
  ),
  amazon: (
    <>
      <path d="M3.4 4.4 8 2.4l4.6 2v4.8L8 11.2 3.4 9.2z" fill="none" stroke="currentColor" strokeWidth="1.4" strokeLinejoin="round" />
      <path d="M3.4 4.4 8 6.4l4.6-2M8 6.4v4.8" fill="none" stroke="currentColor" strokeWidth="1.2" strokeLinejoin="round" />
      <path d="M2.6 13c3.3 1.5 7.5 1.5 10.8 0" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
    </>
  ),
}

type Props = { store: Store; size?: number; decorative?: boolean }

/** Store icon. Decorative by default when a text label sits next to it. */
export function StoreGlyph({ store, size = 14, decorative = false }: Props) {
  const { t } = useTranslation()
  return (
    <svg
      className="glyph"
      width={size}
      height={size}
      viewBox="0 0 16 16"
      fill="currentColor"
      role={decorative ? undefined : 'img'}
      aria-label={decorative ? undefined : t(`store.${store}.name`)}
      aria-hidden={decorative || undefined}
    >
      {!decorative && <title>{t(`store.${store}.name`)}</title>}
      {PATHS[store]}
    </svg>
  )
}
