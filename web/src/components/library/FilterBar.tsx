import { Trans, useTranslation } from 'react-i18next'
import type { Member, Store } from '@/api/types'
import { GridIcon, ListIcon } from '@/components/icons'
import { Avatar } from '@/components/member/Avatar'
import { StoreGlyph } from '@/components/store/StoreGlyph'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import type { OwnershipCounts } from '@/lib/library'
import type { OwnFilter, SortKey, ViewMode } from '@/lib/search'

type Props = {
  group: boolean
  counts: OwnershipCounts
  stores: Store[]
  members: Member[]
  own: OwnFilter
  selectedStores: Store[]
  selectedOwners: number[]
  sort: SortKey
  view: ViewMode
  obscureCount: number
  hideObscure: boolean
  shown: number
  total: number
  meId: number
  onOwn: (own: OwnFilter) => void
  onToggleStore: (store: Store) => void
  onToggleOwner: (userId: number) => void
  onToggleHideObscure: () => void
  onSort: (sort: SortKey) => void
  onView: (view: ViewMode) => void
}

const OWN_ORDER: OwnFilter[] = ['all', 'mine', 'missing', 'everyone']
const SORTS: SortKey[] = ['title', 'recent', 'playtime']

/** Ownership segments, store chips, owner chips, count, sort and view toggle. */
export function FilterBar(p: Props) {
  const { t } = useTranslation()
  return (
    <div className="filters" role="group" aria-label={t('filters.label')}>
      <div className="pills">
        {p.group && (
          <>
            {OWN_ORDER.map((k) => (
              <button
                key={k}
                type="button"
                className="pill"
                aria-pressed={p.own === k}
                onClick={() => p.onOwn(k)}
              >
                {t(`filters.own.${k}`)}
                <span className="n">{p.counts[k]}</span>
              </button>
            ))}
            <span className="divider" aria-hidden="true" />
          </>
        )}
        {p.stores.map((s) => (
          <button
            key={s}
            type="button"
            className="pill icon"
            aria-pressed={p.selectedStores.includes(s)}
            onClick={() => p.onToggleStore(s)}
          >
            <StoreGlyph store={s} size={15} decorative />
            {t(`store.${s}.short`)}
          </button>
        ))}
        {p.group && p.members.length > 1 && (
          <>
            <span className="divider" aria-hidden="true" />
            {p.members.map((m) => (
              <button
                key={m.userId}
                type="button"
                className="pill icon"
                aria-pressed={p.selectedOwners.includes(m.userId)}
                title={t('filters.ownerCount', { count: m.gameCount })}
                onClick={() => p.onToggleOwner(m.userId)}
              >
                <Avatar name={m.displayName} hue={m.avatarHue} size={22} decorative />
                {m.userId === p.meId ? t('filters.you', { name: m.displayName }) : m.displayName}
              </button>
            ))}
          </>
        )}
        {p.obscureCount > 0 && (
          <>
            {(p.stores.length > 0 || (p.group && p.members.length > 1)) && <span className="divider" aria-hidden="true" />}
            <button
              type="button"
              className="pill"
              aria-pressed={p.hideObscure}
              title={t(p.hideObscure ? 'filters.obscure.showHint' : 'filters.obscure.hideHint', {
                count: p.obscureCount,
              })}
              onClick={p.onToggleHideObscure}
            >
              {t('filters.obscure.label')}
              <span className="n">{p.obscureCount}</span>
            </button>
          </>
        )}
      </div>
      <div className="right">
        <span className="kbd" aria-hidden="true">
          <kbd>←</kbd>
          <kbd>→</kbd> {t('filters.hintBrowse')} <kbd>Enter</kbd> {t('filters.hintOpen')}
        </span>
        <span className="count" role="status" aria-live="polite">
          <Trans i18nKey="filters.count" values={{ shown: p.shown, total: p.total }} components={{ b: <b /> }} />
        </span>
        <select
          className="sort"
          aria-label={t('filters.sort.label')}
          value={p.sort}
          onChange={(e) => p.onSort(e.target.value as SortKey)}
        >
          {SORTS.map((k) => (
            <option key={k} value={k}>
              {t(`filters.sort.${k}`)}
            </option>
          ))}
        </select>
        <ToggleGroup
          type="single"
          value={p.view}
          onValueChange={(v) => v && p.onView(v as ViewMode)}
          aria-label={t('filters.view.label')}
        >
          <ToggleGroupItem value="grid" aria-label={t('filters.view.grid')}>
            <GridIcon />
          </ToggleGroupItem>
          <ToggleGroupItem value="list" aria-label={t('filters.view.list')}>
            <ListIcon />
          </ToggleGroupItem>
        </ToggleGroup>
      </div>
    </div>
  )
}
