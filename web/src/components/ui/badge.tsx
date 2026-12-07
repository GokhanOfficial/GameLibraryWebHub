import type { ReactNode } from 'react'

type Props = {
  tone?: 'neutral' | 'ok' | 'warn' | 'danger' | 'accent'
  children: ReactNode
  title?: string
}

/** Small status pill. Colour is never the only signal: the text always says what it is. */
export function Badge({ tone = 'neutral', children, title }: Props) {
  return (
    <span className={`badge-pill ${tone}`} title={title}>
      {children}
    </span>
  )
}
