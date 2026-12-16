// Kalendarz płatności: miniony dni pokazują faktyczne płatności z historii,
// a dzisiejszy i przyszłe - zaplanowane terminy aktywnych subskrypcji.
import { useCoverOpen } from '../../components/subscriptions/CoverToggle'
import { useMemo, useState } from 'react'
import { useAuth } from '../../auth/AuthContext'
import { Icon } from '../../components/ui/Icon'
import { ErrorBox, PageHeader, ServiceAvatar, Spinner } from '../../components/ui/Primitives'
import { useDocumentTitle, useResource } from '../../hooks/useResource'
import { useI18n } from '../../i18n/I18nProvider'
import { errorMessage } from '../../lib/errors'
import { formatMonth, monthISO, toISODate, todayISO } from '../../lib/format'
import { Link, useRouter } from '../../router/Router'

interface DayItem {
  key: string
  subscriptionId: string
  name: string
  amount: number
  currency: string
  converted: number
  planned: boolean
}

export function CalendarPage() {
  const i18n = useI18n()
  const { t, money, locale, date } = i18n
  const { api, user } = useAuth()
  const { query, setQuery } = useRouter()
  useDocumentTitle(t('nav.calendar'))
  const month = /^\d{4}-\d{2}$/.test(query.get('month') ?? '') ? (query.get('month') as string) : monthISO()
  const [y, m] = month.split('-').map(Number)
  const first = new Date(y, m - 1, 1)
  const last = new Date(y, m, 0)
  const today = todayISO()
  const [selected, setSelected] = useState<string | null>(null)
  const [cover] = useCoverOpen() // ta sama preferencja co na pulpicie

  const data = useResource(async () => {
    const from = toISODate(first)
    const to = toISODate(last)
    const [planned, paid] = await Promise.all([
      to >= today ? api.analytics.calendar(from < today ? today : from, to, cover) : Promise.resolve({ baseCurrency: user?.baseCurrency ?? 'PLN', payments: [] }),
      from < today ? api.payments.list({ from, to: to < today ? to : toISODate(new Date(Date.now() - 86_400_000)) }) : Promise.resolve([]),
    ])
    const byDay = new Map<string, DayItem[]>()
    const push = (d: string, item: DayItem) => byDay.set(d, [...(byDay.get(d) ?? []), item])
    for (const p of paid) push(p.date, { key: p.id, subscriptionId: p.subscriptionId, name: p.subscriptionName, amount: p.amount.amount, currency: p.amount.currency, converted: p.converted.amount, planned: false })
    for (const o of planned.payments) push(o.date, { key: `${o.subscriptionId}-${o.date}`, subscriptionId: o.subscriptionId, name: o.name, amount: o.amount.amount, currency: o.amount.currency, converted: o.converted.amount, planned: true })
    return { byDay, base: planned.baseCurrency }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [api, month, cover])

  const weeks = useMemo(() => {
    const startOffset = (first.getDay() + 6) % 7 // tydzień od poniedziałku
    const cells: (string | null)[] = Array.from({ length: startOffset }, () => null)
    for (let d = 1; d <= last.getDate(); d++) cells.push(toISODate(new Date(y, m - 1, d)))
    while (cells.length % 7) cells.push(null)
    const out: (string | null)[][] = []
    for (let i = 0; i < cells.length; i += 7) out.push(cells.slice(i, i + 7))
    return out
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [month])

  const weekdays = useMemo(() => {
    const fmt = new Intl.DateTimeFormat(locale, { weekday: 'short' })
    return Array.from({ length: 7 }, (_, i) => fmt.format(new Date(2024, 0, 1 + i))) // 1.01.2024 to poniedziałek
  }, [locale])

  const go = (offset: number) => {
    setSelected(null)
    setQuery({ month: monthISO(offset, first) })
  }
  const base = data.data?.base ?? user?.baseCurrency ?? 'PLN'
  const monthTotal = data.data ? [...data.data.byDay.values()].flat().reduce((s, i) => s + i.converted, 0) : 0
  const dayItems = selected ? data.data?.byDay.get(selected) ?? [] : []

  return (
    <>
      <PageHeader title={t('nav.calendar')} lead={t('calendar.lead')} />
      <div className="calendar-bar">
        <div className="calendar-nav">
          <button type="button" className="icon-btn" onClick={() => go(-1)} aria-label={t('calendar.prev')}>
            <Icon name="chevronLeft" />
          </button>
          <h2 className="calendar-title" aria-live="polite">
            {formatMonth(month, locale, true)}
          </h2>
          <button type="button" className="icon-btn" onClick={() => go(1)} aria-label={t('calendar.next')}>
            <Icon name="chevronRight" />
          </button>
          {month !== monthISO() && (
            <button type="button" className="btn btn-small" onClick={() => setQuery({ month: undefined })}>
              {t('calendar.today')}
            </button>
          )}
        </div>
        <p className="calendar-total">
          {t('calendar.monthTotal')} <strong className="amount">{money(monthTotal, base)}</strong>
        </p>
      </div>
      <div className="calendar-legend">
        <span>
          <i className="dot dot-paid" /> {t('calendar.paid')}
        </span>
        <span>
          <i className="dot dot-planned" /> {t('calendar.planned')}
        </span>
      </div>

      {data.error ? (
        <ErrorBox message={errorMessage(data.error, i18n)} onRetry={data.reload} />
      ) : data.loading && !data.data ? (
        <Spinner />
      ) : (
        <div className="calendar-layout">
          <table className="calendar" aria-label={formatMonth(month, locale, true)}>
            <thead>
              <tr>
                {weekdays.map((w) => (
                  <th key={w} scope="col">
                    {w}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {weeks.map((week, wi) => (
                <tr key={wi}>
                  {week.map((d, di) => {
                    if (!d) return <td key={di} className="cal-empty" />
                    const items = data.data?.byDay.get(d) ?? []
                    const sum = items.reduce((s, i) => s + i.converted, 0)
                    return (
                      <td key={d} className={[d === today ? 'is-today' : '', d < today ? 'is-past' : '', selected === d ? 'is-selected' : ''].join(' ')}>
                        <button type="button" className="cal-day" onClick={() => setSelected(d)} aria-label={`${date(d, 'long')}${items.length ? `, ${t('calendar.payments', { count: items.length })}` : ''}`}>
                          <span className="cal-num">{Number(d.slice(8))}</span>
                          {items.slice(0, 3).map((i) => (
                            <span key={i.key} className={i.planned ? 'cal-pay planned' : 'cal-pay'}>
                              {i.name}
                            </span>
                          ))}
                          {items.length > 3 && <span className="cal-more">+{items.length - 3}</span>}
                          {sum > 0 && <span className="cal-sum amount">{money(sum, base)}</span>}
                        </button>
                      </td>
                    )
                  })}
                </tr>
              ))}
            </tbody>
          </table>
          <aside className="panel calendar-side" aria-live="polite">
            {selected ? (
              <>
                <h2>{date(selected, 'long')}</h2>
                {dayItems.length === 0 ? (
                  <p className="muted">{t('calendar.noPayments')}</p>
                ) : (
                  <ul className="day-list">
                    {dayItems.map((i) => (
                      <li key={i.key}>
                        <ServiceAvatar name={i.name} size={30} />
                        <div>
                          <Link to={`/panel/subscriptions/${i.subscriptionId}`}>{i.name}</Link>
                          <span className="muted small">{i.planned ? t('calendar.planned') : t('calendar.paid')}</span>
                        </div>
                        <span className="amount">{money(i.amount, i.currency)}</span>
                      </li>
                    ))}
                  </ul>
                )}
              </>
            ) : (
              <p className="muted">{t('calendar.pickDay')}</p>
            )}
          </aside>
        </div>
      )}
    </>
  )
}
