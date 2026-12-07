import { useId } from 'react'

type Props = { size?: number; title?: string; className?: string }

/** GeekGameLibrary mark: geometric G with an emerald play core in a continuous squircle. */
export function Mark({ size = 46, title, className }: Props) {
  const uid = useId()
  const bgId = `${uid}-bg`
  const gId = `${uid}-g`

  return (
    <svg
      className={className ? `mark ${className}` : 'mark'}
      width={size}
      height={size}
      viewBox="0 0 64 64"
      fill="none"
      role={title ? 'img' : undefined}
      aria-label={title}
      aria-hidden={title ? undefined : true}
    >
      <defs>
        <linearGradient id={bgId} x1="16" y1="0" x2="48" y2="64" gradientUnits="userSpaceOnUse">
          <stop className="mark-bg-0" offset="0" />
          <stop className="mark-bg-1" offset="1" />
        </linearGradient>
        <linearGradient id={gId} x1="14" y1="12" x2="50" y2="52" gradientUnits="userSpaceOnUse">
          <stop className="mark-g-0" offset="0" />
          <stop className="mark-g-1" offset="1" />
        </linearGradient>
      </defs>
      <path
        d="M22 0H42C57.5 0 64 6.5 64 22V42C64 57.5 57.5 64 42 64H22C6.5 64 0 57.5 0 42V22C0 6.5 6.5 0 22 0Z"
        fill={`url(#${bgId})`}
      />
      <path
        className="mark-rim"
        d="M22 1.25H42C56.6 1.25 62.75 7.4 62.75 22V42C62.75 56.6 56.6 62.75 42 62.75H22C7.4 62.75 1.25 56.6 1.25 42V22C1.25 7.4 7.4 1.25 22 1.25Z"
        strokeWidth="2.5"
      />
      <path
        d="M46.2 21.8A17.8 17.8 0 1 0 48.2 39.5"
        stroke={`url(#${gId})`}
        strokeWidth="7.5"
        strokeLinecap="round"
      />
      <path
        className="mark-play"
        d="M31.5 25.8C31.5 24.5 32.9 23.7 34 24.4L44.2 30.6C45.3 31.2 45.3 32.8 44.2 33.4L34 39.6C32.9 40.3 31.5 39.5 31.5 38.2V25.8Z"
      />
    </svg>
  )
}
