import { useCallback, useLayoutEffect, useRef, useState } from 'react'

/** Tracks an element's content width with a ResizeObserver. */
export function useElementWidth<T extends HTMLElement>(): [React.RefObject<T | null>, number] {
  const ref = useRef<T | null>(null)
  const [width, setWidth] = useState(0)

  const measure = useCallback(() => {
    if (ref.current) setWidth(ref.current.clientWidth)
  }, [])

  useLayoutEffect(() => {
    const el = ref.current
    if (!el) return
    measure()
    const ro = new ResizeObserver(measure)
    ro.observe(el)
    return () => ro.disconnect()
  }, [measure])

  return [ref, width]
}
