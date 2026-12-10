import { useEffect, useState } from 'react'

/**
 * Current time that ticks (once a second by default) while any of the given deadlines
 * (ISO timestamps) is still in the future. Idle pages do not re-render.
 */
export function useNow(deadlines: (string | null)[], intervalMs = 1000): number {
  const [now, setNow] = useState(() => Date.now())
  const latest = deadlines.reduce((max, d) => Math.max(max, d ? Date.parse(d) : 0), 0)
  const active = latest > now
  useEffect(() => {
    if (!active) return
    const id = window.setInterval(() => setNow(Date.now()), intervalMs)
    // Catch up at once: `now` may be stale if the page sat idle before the deadline appeared.
    const first = window.setTimeout(() => setNow(Date.now()), 0)
    return () => {
      window.clearInterval(id)
      window.clearTimeout(first)
    }
  }, [active, intervalMs])
  return now
}
