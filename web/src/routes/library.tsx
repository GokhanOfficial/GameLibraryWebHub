import { useParams } from '@tanstack/react-router'
import { LibraryPage } from '@/components/library/LibraryPage'

/** Route adapter: `/l/$scope`. Lazy-loaded so the cover wall stays out of the first bundle. */
export function LibraryRoute() {
  const { scope } = useParams({ strict: false })
  return scope ? <LibraryPage key={scope} scope={scope} /> : null
}
