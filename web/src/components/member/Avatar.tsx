import { cssVars, initialOf } from '@/lib/members'

type Props = {
  name: string
  hue: number
  size?: number
  className?: string
  /** Hide from assistive tech when the name is already announced next to it. */
  decorative?: boolean
}

/** Round member avatar: initial on the member's colour, name as tooltip. */
export function Avatar({ name, hue, size, className, decorative = false }: Props) {
  return (
    <span
      className={className ? `av ${className}` : 'av'}
      style={cssVars(size ? { '--h': hue, '--s': `${size}px` } : { '--h': hue })}
      title={name}
      role={decorative ? undefined : 'img'}
      aria-label={decorative ? undefined : name}
      aria-hidden={decorative || undefined}
    >
      {initialOf(name)}
    </span>
  )
}
