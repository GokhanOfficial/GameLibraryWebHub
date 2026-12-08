import { Check, ChevronDown, X } from 'lucide-react'
import { DropdownMenu as DropdownMenuPrimitive } from 'radix-ui'
import { Trans, useTranslation } from 'react-i18next'
import type { Member, OwnershipCounts, Store } from '@/api/types'
import { GridIcon, ListIcon } from '@/components/icons'
import { Avatar } from '@/components/member/Avatar'
import { StoreGlyph } from '@/components/store/StoreGlyph'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRadioGroup,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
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
  shown: number
  total: number
  meId: number
  onOwn: (own: OwnFilter) => void
  onToggleStore: (store: Store) => void
  onClearStores: () => void
  onToggleOwner: (userId: number) => void
  onClearOwners: () => void
  onClearFilters: () => void
  onSort: (sort: SortKey) => void
  onView: (view: ViewMode) => void
}

const OWN_ORDER: OwnFilter[] = ['all', 'mine', 'missing', 'everyone']
const SORTS: SortKey[] = ['title', 'recent', 'playtime']
const FMENU_CLASS =
  'max-h-[min(340px,var(--radix-dropdown-menu-content-available-height))] rounded-2xl border-[1.5px] p-1.5 shadow-[0_18px_40px_-14px_rgba(15,20,30,0.22),0_4px_12px_-4px_rgba(15,20,30,0.08)] dark:shadow-[0_22px_48px_-12px_rgba(0,0,0,0.6),0_4px_14px_-4px_rgba(0,0,0,0.36)]'

/** Compact filter menus (ownership, stores, members), count, sort and view toggle. */
export function FilterBar(p: Props) {
  const { t } = useTranslation()

  const ownActive = p.group && p.own !== 'all'
  const storesActive = p.selectedStores.length > 0
  const ownersActive = p.group && p.selectedOwners.length > 0
  const hasActiveFilters = ownActive || storesActive || ownersActive

  const singleStore = p.selectedStores.length === 1 ? p.selectedStores[0] : null
  const singleOwner =
    p.selectedOwners.length === 1
      ? p.members.find((m) => m.userId === p.selectedOwners[0]) ?? null
      : null

  const storesAriaLabel = storesActive
    ? `${t('filters.stores.label')}: ${p.selectedStores.map((s) => t(`store.${s}.short`)).join(', ')}`
    : t('filters.stores.label')
  const selectedOwnerNames = p.selectedOwners
    .map((id) => p.members.find((m) => m.userId === id)?.displayName)
    .filter((name): name is string => Boolean(name))
  const membersAriaLabel =
    selectedOwnerNames.length > 0
      ? `${t('filters.members.label')}: ${selectedOwnerNames.join(', ')}`
      : t('filters.members.label')

  const showStoresMenu = p.stores.length > 0
  const showMembersMenu = p.group && p.members.length > 1
  const showMenus = p.group || showStoresMenu || showMembersMenu || hasActiveFilters

  return (
    <div className="filters" role="group" aria-label={t('filters.label')}>
      {showMenus && (
        <div className="pills">
          {p.group && (
            <DropdownMenu modal={false}>
              <DropdownMenuTrigger asChild>
                <button
                  type="button"
                  className="pill fpill"
                  data-active={ownActive || undefined}
                  aria-label={`${t('filters.own.label')}: ${t(`filters.own.${p.own}`)}`}
                >
                  <span>{t(`filters.own.${p.own}`)}</span>
                  <span className="n">{p.counts[p.own]}</span>
                  <ChevronDown className="chev" size={14} aria-hidden="true" />
                </button>
              </DropdownMenuTrigger>
              <DropdownMenuContent
                align="start"
                sideOffset={8}
                collisionPadding={12}
                className={`${FMENU_CLASS} min-w-[216px]`}
              >
                <DropdownMenuRadioGroup value={p.own} onValueChange={(v) => p.onOwn(v as OwnFilter)}>
                  {OWN_ORDER.map((k) => (
                    <DropdownMenuPrimitive.RadioItem key={k} value={k} className="fmenu-item">
                      <span className="fmenu-check" aria-hidden="true">
                        <DropdownMenuPrimitive.ItemIndicator>
                          <Check size={14} strokeWidth={2.75} />
                        </DropdownMenuPrimitive.ItemIndicator>
                      </span>
                      <span className="fmenu-label">{t(`filters.own.${k}`)}</span>
                      <span className="fmenu-count">{p.counts[k]}</span>
                    </DropdownMenuPrimitive.RadioItem>
                  ))}
                </DropdownMenuRadioGroup>
              </DropdownMenuContent>
            </DropdownMenu>
          )}

          {showStoresMenu && (
            <DropdownMenu modal={false}>
              <DropdownMenuTrigger asChild>
                <button
                  type="button"
                  className={singleStore ? 'pill fpill icon' : 'pill fpill'}
                  data-active={storesActive || undefined}
                  aria-label={storesAriaLabel}
                >
                  {singleStore ? (
                    <>
                      <StoreGlyph store={singleStore} size={15} decorative />
                      <span>{t(`store.${singleStore}.short`)}</span>
                    </>
                  ) : (
                    <>
                      <span>{t('filters.stores.label')}</span>
                      {p.selectedStores.length >= 2 && (
                        <span className="fbadge">{p.selectedStores.length}</span>
                      )}
                    </>
                  )}
                  <ChevronDown className="chev" size={14} aria-hidden="true" />
                </button>
              </DropdownMenuTrigger>
              <DropdownMenuContent
                align="start"
                sideOffset={8}
                collisionPadding={12}
                className={`${FMENU_CLASS} min-w-[196px]`}
              >
                {p.stores.map((s) => {
                  const checked = p.selectedStores.includes(s)
                  return (
                    <DropdownMenuPrimitive.CheckboxItem
                      key={s}
                      checked={checked}
                      onCheckedChange={() => p.onToggleStore(s)}
                      onSelect={(e) => e.preventDefault()}
                      className="fmenu-item"
                    >
                      <span className="fmenu-box" aria-hidden="true">
                        <DropdownMenuPrimitive.ItemIndicator>
                          <Check size={11} strokeWidth={3} />
                        </DropdownMenuPrimitive.ItemIndicator>
                      </span>
                      <StoreGlyph store={s} size={15} decorative />
                      <span className="fmenu-label">{t(`store.${s}.short`)}</span>
                    </DropdownMenuPrimitive.CheckboxItem>
                  )
                })}
                {storesActive && (
                  <>
                    <DropdownMenuSeparator className="mx-1 my-1.5" />
                    <DropdownMenuItem
                      onSelect={() => p.onClearStores()}
                      className="fmenu-clear rounded-[10px] px-2.5 py-2 text-[13px] font-bold text-dim focus:text-ink cursor-pointer"
                    >
                      <X size={14} aria-hidden="true" />
                      <span>{t('filters.clear')}</span>
                    </DropdownMenuItem>
                  </>
                )}
              </DropdownMenuContent>
            </DropdownMenu>
          )}

          {showMembersMenu && (
            <DropdownMenu modal={false}>
              <DropdownMenuTrigger asChild>
                <button
                  type="button"
                  className={singleOwner ? 'pill fpill icon' : 'pill fpill'}
                  data-active={ownersActive || undefined}
                  aria-label={membersAriaLabel}
                >
                  {singleOwner ? (
                    <>
                      <Avatar name={singleOwner.displayName} hue={singleOwner.avatarHue} size={22} decorative />
                      <span className="fpill-name">
                        {singleOwner.userId === p.meId
                          ? t('filters.you', { name: singleOwner.displayName })
                          : singleOwner.displayName}
                      </span>
                    </>
                  ) : (
                    <>
                      <span>{t('filters.members.label')}</span>
                      {p.selectedOwners.length > 0 && (
                        <span className="fbadge">{p.selectedOwners.length}</span>
                      )}
                    </>
                  )}
                  <ChevronDown className="chev" size={14} aria-hidden="true" />
                </button>
              </DropdownMenuTrigger>
              <DropdownMenuContent
                align="start"
                sideOffset={8}
                collisionPadding={12}
                className={`${FMENU_CLASS} min-w-[236px]`}
              >
                {p.members.map((m) => {
                  const checked = p.selectedOwners.includes(m.userId)
                  const name =
                    m.userId === p.meId ? t('filters.you', { name: m.displayName }) : m.displayName
                  return (
                    <DropdownMenuPrimitive.CheckboxItem
                      key={m.userId}
                      checked={checked}
                      onCheckedChange={() => p.onToggleOwner(m.userId)}
                      onSelect={(e) => e.preventDefault()}
                      className="fmenu-item"
                      title={t('filters.ownerCount', { count: m.gameCount })}
                    >
                      <span className="fmenu-box" aria-hidden="true">
                        <DropdownMenuPrimitive.ItemIndicator>
                          <Check size={11} strokeWidth={3} />
                        </DropdownMenuPrimitive.ItemIndicator>
                      </span>
                      <Avatar name={m.displayName} hue={m.avatarHue} size={22} decorative />
                      <span className="fmenu-label">{name}</span>
                      <span className="fmenu-count">{m.gameCount}</span>
                    </DropdownMenuPrimitive.CheckboxItem>
                  )
                })}
                {ownersActive && (
                  <>
                    <DropdownMenuSeparator className="mx-1 my-1.5" />
                    <DropdownMenuItem
                      onSelect={() => p.onClearOwners()}
                      className="fmenu-clear rounded-[10px] px-2.5 py-2 text-[13px] font-bold text-dim focus:text-ink cursor-pointer"
                    >
                      <X size={14} aria-hidden="true" />
                      <span>{t('filters.clear')}</span>
                    </DropdownMenuItem>
                  </>
                )}
              </DropdownMenuContent>
            </DropdownMenu>
          )}

          {hasActiveFilters && (
            <button
              type="button"
              className="pill pill-clear"
              aria-label={t('filters.clearAll')}
              onClick={p.onClearFilters}
            >
              <X size={14} aria-hidden="true" />
              <span>{t('filters.clear')}</span>
            </button>
          )}
        </div>
      )}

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
