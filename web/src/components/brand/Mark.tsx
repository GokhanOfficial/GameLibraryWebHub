type Props = { size?: number; title?: string; className?: string }

/** GeekGameLibrary mark: three member-colour dots in a rounded frame. */
export function Mark({ size = 40, title, className }: Props) {
  return (
    <svg
      className={className ? `mark ${className}` : 'mark'}
      width={size}
      height={size}
      viewBox="0 0 40 40"
      role={title ? 'img' : undefined}
      aria-label={title}
      aria-hidden={title ? undefined : true}
    >
      <rect x="3" y="3" width="34" height="34" rx="12" fill="none" stroke="var(--ink)" strokeWidth="2.5" />
      <rect x="9" y="9" width="22" height="22" rx="7" fill="var(--ink)" />
      <circle cx="15.5" cy="20" r="3" fill="oklch(0.78 0.16 75)" />
      <circle cx="20" cy="20" r="3" fill="oklch(0.66 0.16 255)" />
      <circle cx="24.5" cy="20" r="3" fill="oklch(0.68 0.18 5)" />
    </svg>
  )
}
