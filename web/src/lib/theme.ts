import { useSyncExternalStore } from 'react'

export type Theme = 'light' | 'dark' | 'system'

const STORAGE_KEY = 'ggl.theme'
const listeners = new Set<() => void>()
const media = window.matchMedia('(prefers-color-scheme: dark)')

function readStored(): Theme {
  try {
    const v = localStorage.getItem(STORAGE_KEY)
    if (v === 'light' || v === 'dark' || v === 'system') return v
  } catch {
    // storage may be unavailable (private mode); fall through
  }
  return 'system'
}

let current: Theme = readStored()

function apply() {
  const dark = current === 'dark' || (current === 'system' && media.matches)
  document.documentElement.classList.toggle('dark', dark)
  document.documentElement.style.colorScheme = dark ? 'dark' : 'light'
}

export function setTheme(theme: Theme) {
  current = theme
  try {
    localStorage.setItem(STORAGE_KEY, theme)
  } catch {
    // ignore: the choice just will not persist
  }
  apply()
  listeners.forEach((l) => l())
}

/** Applies the stored theme and follows system changes. Call once before render. */
export function initTheme() {
  apply()
  media.addEventListener('change', () => {
    if (current === 'system') apply()
  })
}

function subscribe(cb: () => void) {
  listeners.add(cb)
  return () => listeners.delete(cb)
}

/** True when the dark palette is currently applied (explicit choice or system). */
export function useIsDark(): boolean {
  return useSyncExternalStore(
    (cb) => {
      listeners.add(cb)
      media.addEventListener('change', cb)
      return () => {
        listeners.delete(cb)
        media.removeEventListener('change', cb)
      }
    },
    () => current === 'dark' || (current === 'system' && media.matches),
  )
}

export function useTheme(): [Theme, (t: Theme) => void] {
  const theme = useSyncExternalStore(subscribe, () => current)
  return [theme, setTheme]
}
