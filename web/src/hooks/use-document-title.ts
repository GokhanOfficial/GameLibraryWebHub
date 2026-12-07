import { useEffect } from 'react'

/** Sets `document.title` to "<title> · GeekGameLibrary" while the page is mounted. */
export function useDocumentTitle(title: string | null | undefined) {
  useEffect(() => {
    document.title = title ? `${title} · GeekGameLibrary` : 'GeekGameLibrary'
    return () => {
      document.title = 'GeekGameLibrary'
    }
  }, [title])
}
