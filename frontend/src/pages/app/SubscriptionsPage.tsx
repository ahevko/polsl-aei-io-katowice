// Lista subskrypcji (UC "Przeglądaj listę subskrypcji", extend: "Filtruj
// i sortuj subskrypcje"). Filtry są w adresie strony - można je dodać do
// zakładek i wrócić do tego samego widoku po odświeżeniu.
import { useEffect, useRef, useState } from 'react'
import { CYCLES } from '../../api/types'
import type { BillingCycle, SortField, Subscription, SubscriptionStatus } from '../../api/types'
import { useAuth } from '../../auth/AuthContext'
import { Invitations, isInvitation, isVisible } from '../../components/subscriptions/Invitations'
import { SharedBadge } from '../../components/subscriptions/Sharing'
import { useSubscriptionActions } from '../../components/subscriptions/useSubscriptionActions'
import { Icon } from '../../components/ui/Icon'
import { Amount, EmptyState, ErrorBox, PageHeader, Segmented, ServiceAvatar, Spinner, StatusBadge, cssVars } from '../../components/ui/Primitives'
import { useDictionaries } from '../../hooks/useDictionaries'
import { useDebounced, useDocumentTitle, useResource } from '../../hooks/useResource'
import { useI18n } from '../../i18n/I18nProvider'
import { errorMessage } from '../../lib/errors'
import { daysUntil } from '../../lib/format'
import { PrefKeys, readPref, writePref } from '../../lib/prefs'
import { Link, useRouter } from '../../router/Router'

/** "dziś", "jutro", "za 3 dni", "5 dni temu" - z wyróżnieniem bliskich terminów. */
export function DueLabel({ date }: { date: string }) {
  const { t, date: fmt } = useI18n()
  const d = daysUntil(date)
  const text = d === 0 ? t('due.today') : d === 1 ? t('due.tomorrow') : d > 1 ? t('due.inDays', { count: d }) : t('due.ago', { count: -d })
  return (
    <span className={`due${d >= 0 && d <= 3 ? ' due-soon' : ''}`} title={fmt(date, 'long')}>
      {fmt(date)} <span className="due-rel">({text})</span>
    </span>
  )
}

export function SubscriptionsPage() {
  const i18n = useI18n()
  const { t } = i18n
  const { api } = useAuth()
  const { query, setQuery } = useRouter()
  const { categories, categoryName, categoryColor } = useDictionaries()
  useDocumentTitle(t('nav.subscriptions'))

  const [text, setText] = useState(query.get('q') ?? '')
  const q = useDebounced(text, 300)
  const status = (query.get('status') ?? '') as SubscriptionStatus | ''
  const category = query.get('category') ?? ''
  const cycle = (query.get('cycle') ?? '') as BillingCycle | ''
  const sort = (query.get('sort') ?? 'next') as SortField
  const order = (query.get('order') ?? 'asc') as 'asc' | 'desc'
  const [view, setView] = useState<'table' | 'cards'>(() => (readPref(PrefKeys.subsView) === 'cards' ? 'cards' : 'table'))
  const searchRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    if ((query.get('q') ?? '') !== q) setQuery({ q })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [q])

  // skrót klawiszowy "/" - przejście do wyszukiwarki
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const tag = (e.target as HTMLElement).tagName
      if (e.key === '/' && tag !== 'INPUT' && tag !== 'TEXTAREA' && tag !== 'SELECT') {
        e.preventDefault()
        searchRef.current?.focus()
      }
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [])

  const list = useResource(() => api.subscriptions.list({ q, status, category, cycle, sort, order }), [api, q, status, category, cycle, sort, order])
  const actions = useSubscriptionActions((updated, id) => {
    list.setData((prev) => (updated ? (prev ?? []).map((x) => (x.id === id ? updated : x)) : (prev ?? []).filter((x) => x.id !== id)))
  })

  const filtered = q !== '' || status !== '' || category !== '' || cycle !== ''
  const all = list.data ?? []
  const invitations = all.filter(isInvitation)
  const items = all.filter(isVisible)
  const replace = (u: Subscription) => list.setData((prev) => (prev ?? []).map((x) => (x.id === u.id ? u : x)))
  const ariaSort = (field: SortField): 'ascending' | 'descending' | undefined => (sort === field ? (order === 'asc' ? 'ascending' : 'descending') : undefined)
  const sortBy = (field: SortField) => setQuery({ sort: field, order: sort === field && order === 'asc' ? 'desc' : 'asc' })

  return (
    <>
      <PageHeader
        title={t('nav.subscriptions')}
        lead={
          <>
            {t('subs.lead')} <span className="kbd-hint">{t('subs.searchHint')}</span>
          </>
        }
        actions={
          <Link to="/panel/subscriptions/new" className="btn btn-primary">
            <Icon name="plus" /> {t('subs.add')}
          </Link>
        }
      />

      <div className="toolbar" role="search">
        <label className="search">
          <Icon name="search" size={16} />
          <span className="sr-only">{t('subs.filters.search')}</span>
          <input ref={searchRef} type="search" value={text} onChange={(e) => setText(e.target.value)} placeholder={t('subs.filters.searchPlaceholder')} maxLength={100} />
          <kbd className="kbd-hint" aria-hidden="true">
            /
          </kbd>
        </label>
        <select value={category} onChange={(e) => setQuery({ category: e.target.value })} aria-label={t('subs.filters.category')}>
          <option value="">{t('subs.filters.allCategories')}</option>
          {categories.map((c) => (
            <option key={c.id} value={c.id}>
              {categoryName(c.id)}
            </option>
          ))}
        </select>
        <select value={cycle} onChange={(e) => setQuery({ cycle: e.target.value })} aria-label={t('subs.filters.cycle')}>
          <option value="">{t('subs.filters.allCycles')}</option>
          {CYCLES.map((c) => (
            <option key={c} value={c}>
              {t(`cycle.${c}`)}
            </option>
          ))}
        </select>
        <Segmented
          value={status}
          onChange={(v) => setQuery({ status: v })}
          label={t('subs.filters.status')}
          options={[
            { value: '', label: t('subs.filters.all') },
            { value: 'ACTIVE', label: t('subs.status.ACTIVE') },
            { value: 'PAUSED', label: t('subs.status.PAUSED') },
          ]}
        />
        <div className="toolbar-end">
          <select value={`${sort}:${order}`} onChange={(e) => setQuery({ sort: e.target.value.split(':')[0], order: e.target.value.split(':')[1] })} aria-label={t('subs.sort.label')}>
            <option value="next:asc">{t('subs.sort.nextAsc')}</option>
            <option value="next:desc">{t('subs.sort.nextDesc')}</option>
            <option value="cost:desc">{t('subs.sort.costDesc')}</option>
            <option value="cost:asc">{t('subs.sort.costAsc')}</option>
            <option value="name:asc">{t('subs.sort.nameAsc')}</option>
            <option value="name:desc">{t('subs.sort.nameDesc')}</option>
          </select>
          <Segmented
            value={view}
            onChange={(v) => {
              setView(v)
              writePref(PrefKeys.subsView, v)
            }}
            label={t('subs.view.label')}
            options={[
              { value: 'table', label: t('subs.view.table') },
              { value: 'cards', label: t('subs.view.cards') },
            ]}
          />
        </div>
      </div>

      <Invitations items={invitations} onChanged={replace} />

      {list.error ? (
        <ErrorBox message={errorMessage(list.error, i18n)} onRetry={list.reload} />
      ) : list.loading && !list.data ? (
        <Spinner />
      ) : items.length === 0 ? (
        <div className="panel">
          {filtered ? (
            <EmptyState
              icon="search"
              title={t('subs.empty.filteredTitle')}
              text={t('subs.empty.filteredText')}
              action={
                <button
                  type="button"
                  className="btn"
                  onClick={() => {
                    setText('')
                    setQuery({ q: undefined, status: undefined, category: undefined, cycle: undefined })
                  }}
                >
                  {t('subs.filters.clear')}
                </button>
              }
            />
          ) : (
            <EmptyState
              icon="layers"
              title={t('subs.empty.title')}
              text={t('subs.empty.text')}
              action={
                <Link to="/panel/subscriptions/new" className="btn btn-primary">
                  <Icon name="plus" /> {t('subs.add')}
                </Link>
              }
            />
          )}
        </div>
      ) : view === 'table' ? (
        <div className="table-wrap">
          <table className="table subs-table">
            <caption className="sr-only">{t('subs.tableCaption', { count: items.length })}</caption>
            <thead>
              <tr>
                <th scope="col" aria-sort={ariaSort('name')}>
                  <SortHeader field="name" sort={sort} order={order} onSort={sortBy} label={t('subs.cols.name')} />
                </th>
                <th scope="col">{t('subs.cols.categories')}</th>
                <th scope="col" className="num">
                  {t('subs.cols.price')}
                </th>
                <th scope="col" className="num" aria-sort={ariaSort('cost')}>
                  <SortHeader field="cost" sort={sort} order={order} onSort={sortBy} label={t('subs.cols.monthly')} />
                </th>
                <th scope="col" aria-sort={ariaSort('next')}>
                  <SortHeader field="next" sort={sort} order={order} onSort={sortBy} label={t('subs.cols.next')} />
                </th>
                <th scope="col" className="col-status">
                  {t('subs.cols.status')}
                </th>
                <th scope="col">
                  <span className="sr-only">{t('subs.cols.actions')}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {items.map((s) => (
                <tr key={s.id} className={s.status === 'PAUSED' ? 'is-paused' : ''}>
                  <td>
                    <div className="cell-name">
                      <ServiceAvatar name={s.name} size={32} muted={s.status === 'PAUSED'} />
                      <span className="cell-title">
                        <Link to={`/panel/subscriptions/${s.id}`}>{s.name}</Link>
                        {s.typeName && <span className="muted small"> {s.typeName}</span>}
                        <SharedBadge s={s} />
                      </span>
                    </div>
                  </td>
                  <td>
                    <CategoryTags ids={s.categoryIds} name={categoryName} color={categoryColor} />
                  </td>
                  <td className="num">
                    <Amount value={s.price} /> <span className="muted small">/ {t(`cycleShort.${s.cycle}`)}</span>
                  </td>
                  <td className="num">
                    <Amount value={s.myMonthlyCost} />
                    {s.shared && <span className="muted small share-note">{t('sharing.yourPercent', { share: s.myShare })}</span>}
                  </td>
                  <td>
                    {s.status === 'ACTIVE' ? (
                      <DueLabel date={s.nextPaymentDate} />
                    ) : (
                      <>
                        <span className="muted col-status">-</span>
                        <span className="status-inline">
                          <StatusBadge status={s.status} />
                        </span>
                      </>
                    )}
                  </td>
                  <td className="col-status">
                    <StatusBadge status={s.status} />
                  </td>
                  <td className="actions-cell">
                    <RowActions s={s} actions={actions} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <ul className="sub-cards">
          {items.map((s) => (
            <li key={s.id} className={s.status === 'PAUSED' ? 'sub-card is-paused' : 'sub-card'}>
              <div className="sub-card-head">
                <ServiceAvatar name={s.name} size={40} muted={s.status === 'PAUSED'} />
                <div>
                  <Link to={`/panel/subscriptions/${s.id}`} className="sub-card-name">
                    {s.name}
                  </Link>
                  {s.typeName && <span className="muted small"> {s.typeName}</span>} <SharedBadge s={s} />
                  <CategoryTags ids={s.categoryIds} name={categoryName} color={categoryColor} />
                </div>
                <RowActions s={s} actions={actions} />
              </div>
              <div className="sub-card-body">
                <div>
                  <span className="muted small">{s.shared ? t('sharing.yourPercent', { share: s.myShare }) : t(`cycle.${s.cycle}`)}</span>
                  <Amount value={s.shared ? s.myPrice : s.price} strong />
                </div>
                <div>
                  <span className="muted small">{t('subs.cols.next')}</span>
                  {s.status === 'ACTIVE' ? <DueLabel date={s.nextPaymentDate} /> : <StatusBadge status={s.status} />}
                </div>
              </div>
            </li>
          ))}
        </ul>
      )}
      {actions.resumeDialog}
    </>
  )
}

function SortHeader(props: { field: SortField; sort: SortField; order: 'asc' | 'desc'; onSort: (f: SortField) => void; label: string }) {
  const active = props.sort === props.field
  return (
    <button type="button" className={`sort-btn${active ? ' active' : ''}`} onClick={() => props.onSort(props.field)}>
      {props.label}
      {active && <Icon name="chevronDown" size={14} className={props.order === 'asc' ? 'flip' : ''} />}
    </button>
  )
}

export function CategoryTags({ ids, name, color }: { ids: string[]; name: (id: string) => string; color: (id: string) => string }) {
  return (
    <span className="tags">
      {ids.map((id) => (
        <span key={id} className="tag" style={cssVars({ '--tag-color': color(id) })}>
          {name(id)}
        </span>
      ))}
    </span>
  )
}

function RowActions({ s, actions }: { s: Subscription; actions: ReturnType<typeof useSubscriptionActions> }) {
  const { t } = useI18n()
  const { navigate } = useRouter()
  const [open, setOpen] = useState(false)
  // menu ma pozycję "fixed", żeby nie przycinał go przewijany kontener tabeli
  const [pos, setPos] = useState<{ top: number; right: number; up: boolean }>({ top: 0, right: 0, up: false })
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!open) return
    const close = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false)
    }
    const esc = (e: KeyboardEvent) => e.key === 'Escape' && setOpen(false)
    const hide = () => setOpen(false)
    document.addEventListener('mousedown', close)
    document.addEventListener('keydown', esc)
    window.addEventListener('scroll', hide, true)
    window.addEventListener('resize', hide)
    return () => {
      document.removeEventListener('mousedown', close)
      document.removeEventListener('keydown', esc)
      window.removeEventListener('scroll', hide, true)
      window.removeEventListener('resize', hide)
    }
  }, [open])
  const toggle = (btn: HTMLButtonElement) => {
    if (!open) {
      const r = btn.getBoundingClientRect()
      const up = r.bottom + 250 > window.innerHeight && r.top > 250
      setPos({ top: up ? r.top - 4 : r.bottom + 4, right: Math.max(window.innerWidth - r.right, 8), up })
    }
    setOpen((o) => !o)
  }
  const run = (fn: () => void) => {
    setOpen(false)
    fn()
  }
  return (
    <div className="dropdown row-actions" ref={ref}>
      <button type="button" className="icon-btn" aria-haspopup="true" aria-expanded={open} aria-label={t('subs.actions.menu', { name: s.name })} onClick={(e) => toggle(e.currentTarget)}>
        <Icon name="more" />
      </button>
      {open && (
        <div className={pos.up ? 'dropdown-panel menu menu-fixed up' : 'dropdown-panel menu menu-fixed'} role="menu" style={{ top: pos.top, right: pos.right }}>
          {s.canEdit && (
            <button type="button" role="menuitem" className="menu-item" onClick={() => run(() => navigate(`/panel/subscriptions/${s.id}/edit`))}>
              <Icon name="edit" /> {t('subs.actions.edit')}
            </button>
          )}
          {!s.canEdit ? null : s.status === 'ACTIVE' ? (
            <button type="button" role="menuitem" className="menu-item" onClick={() => run(() => actions.pause(s))}>
              <Icon name="pause" /> {t('subs.actions.pause')}
            </button>
          ) : (
            <button type="button" role="menuitem" className="menu-item" onClick={() => run(() => actions.resume(s))}>
              <Icon name="play" /> {t('subs.actions.resume')}
            </button>
          )}
          <button type="button" role="menuitem" className="menu-item" onClick={() => run(() => actions.duplicate(s))}>
            <Icon name="copy" /> {t('subs.actions.duplicate')}
          </button>
          {s.url && (
            <a role="menuitem" className="menu-item" href={s.url} target="_blank" rel="noopener noreferrer nofollow" onClick={() => setOpen(false)}>
              <Icon name="external" /> {t('subs.actions.open')}
            </a>
          )}
          {s.role === 'OWNER' ? (
            <button type="button" role="menuitem" className="menu-item danger" onClick={() => run(() => void actions.remove(s))}>
              <Icon name="trash" /> {t('subs.actions.delete')}
            </button>
          ) : (
            <button type="button" role="menuitem" className="menu-item danger" onClick={() => run(() => void actions.leave(s))}>
              <Icon name="logout" /> {t('sharing.leave')}
            </button>
          )}
        </div>
      )}
    </div>
  )
}
