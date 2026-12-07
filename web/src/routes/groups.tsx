import { useParams } from '@tanstack/react-router'
import { GroupPage } from '@/components/groups/GroupPage'
import { GroupsPage } from '@/components/groups/GroupsPage'

/** Route adapter: `/groups`. */
export function GroupsRoute() {
  return <GroupsPage />
}

/** Route adapter: `/groups/$id`. A malformed id is treated like a group that does not exist. */
export function GroupRoute() {
  const { id } = useParams({ strict: false })
  const numeric = Number(id)
  return Number.isInteger(numeric) && numeric > 0 ? <GroupPage key={numeric} id={numeric} /> : <GroupPage key="x" id={0} />
}
