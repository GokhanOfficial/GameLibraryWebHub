import type { CSSProperties } from 'react'

/** Typed helper for inline CSS custom properties. */
export function cssVars(vars: Record<string, string | number>): CSSProperties {
  return vars as CSSProperties
}

export function initialOf(name: string): string {
  const first = [...name.trim()][0]
  return first ? first.toLocaleUpperCase() : '?'
}

/** Library initials for the rail: "Friday Night" -> "FN", "Home" -> "H". */
export function railInitials(name: string): string {
  const words = name.trim().split(/\s+/).filter(Boolean)
  if (words.length === 0) return '?'
  if (words.length === 1) return initialOf(words[0] ?? '')
  return words
    .slice(0, 2)
    .map((w) => initialOf(w))
    .join('')
}

/** First word of a library name, used as the rail label. */
export function railLabel(name: string): string {
  return name.trim().split(/\s+/)[0] ?? name
}

/** Stable muted colour per game, used for placeholders and the detail tint. */
export function gameColor(id: number): string {
  const hue = (Math.imul(id, 2654435761) >>> 0) % 360
  return `hsl(${hue} 46% 30%)`
}
