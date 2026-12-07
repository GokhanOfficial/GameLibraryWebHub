import type { GameOwner, Member } from '@/api/types'
import { Avatar } from './Avatar'

type Props = { owners: GameOwner[]; members: ReadonlyMap<number, Member>; size?: number }

/** Overlapping avatars of everyone in the library who owns a game. */
export function OwnerStack({ owners, members, size }: Props) {
  return (
    <span className="stack">
      {owners.map((o) => {
        const m = members.get(o.userId)
        return m ? (
          <Avatar key={o.userId} name={m.displayName} hue={m.avatarHue} size={size} decorative />
        ) : null
      })}
    </span>
  )
}
