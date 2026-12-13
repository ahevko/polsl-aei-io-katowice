// Historia płatności (UC "Przeglądaj historię płatności", include: Przelicz
// kwoty na walutę użytkownika; extend: Edycja płatności, Eksportuj dane
// do CSV) oraz import historii z pliku CSV.
import { useMemo } from 'react'
import { useAuth } from '../../auth/AuthContext'
import { PaymentsTable } from '../../components/payments/PaymentsTable'
import { Icon } from '../../components/ui/Icon'
import { ErrorBox, PageHeader } from '../../components/ui/Primitives'
import { useDocumentTitle, useResource } from '../../hooks/useResource'
import { useI18n } from '../../i18n/I18nProvider'
import { errorMessage } from '../../lib/errors'
import { toISODate } from '../../lib/format'
import { useRouter } from '../../router/Router'

type Preset = '' | '30d' | 'thisYear' | 'lastYear' | '12m'

function presetRange(p: Preset): { from?: string; to?: string } {
  const now = new Date()
  switch (p) {
    case '30d':
      return { from: toISODate(new Date(now.getFullYear(), now.getMonth(), now.getDate() - 30)) }
    case '12m':
      return { from: toISODate(new Date(now.getFullYear() - 1, now.getMonth(), now.getDate())) }
    case 'thisYear':
      return { from: `${now.getFullYear()}-01-01` }
    case 'lastYear':
      return { from: `${now.getFullYear() - 1}-01-01`, to: `${now.getFullYear() - 1}-12-31` }
    default:
      return {}
  }
}

export function HistoryPage() {
  const i18n = useI18n()
  const { t, money } = i18n
  const { api, user } = useAuth()
  const { query, setQuery } = useRouter()
  useDocumentTitle(t('nav.history'))
  const subscriptionId = query.get('subscription') ?? ''
  const from = query.get('from') ?? ''
  const to = query.get('to') ?? ''

  const subs = useResource(() => api.subscriptions.list({ sort: 'name' }), [api])
  const filter = { subscriptionId: subscriptionId || undefined, from: from || undefined, to: to || undefined }
  const payments = useResource(() => api.payments.list(filter), [api, subscriptionId, from, to])

  const total = useMemo(() => (payments.data ?? []).reduce((s, p) => s + p.converted.amount, 0), [payments.data])
  const base = payments.data?.[0]?.converted.currency ?? user?.baseCurrency ?? 'PLN'
  const filtered = subscriptionId !== '' || from !== '' || to !== ''

  return (
    <>
      <PageHeader
        title={t('nav.history')}
        lead={t('history.lead')}
        actions={
          <a className="btn btn-primary" href={api.payments.exportUrl(filter)} download>
            <Icon name="download" /> {filtered ? t('history.exportFiltered') : t('history.export')}
          </a>
        }
      />

      <div className="toolbar">
        <select value={subscriptionId} onChange={(e) => setQuery({ subscription: e.target.value })} aria-label={t('history.filters.subscription')}>
          <option value="">{t('history.filters.allSubscriptions')}</option>
          {(subs.data ?? []).map((s) => (
            <option key={s.id} value={s.id}>
              {s.name}
            </option>
          ))}
        </select>
        <label className="inline-field">
          <span>{t('history.filters.from')}</span>
          <input type="date" value={from} onChange={(e) => setQuery({ from: e.target.value })} />
        </label>
        <label className="inline-field">
          <span>{t('history.filters.to')}</span>
          <input type="date" value={to} onChange={(e) => setQuery({ to: e.target.value })} />
        </label>
        <select
          value=""
          onChange={(e) => {
            const r = presetRange(e.target.value as Preset)
            setQuery({ from: r.from ?? '', to: r.to ?? '' })
          }}
          aria-label={t('history.filters.preset')}
        >
          <option value="">{t('history.filters.preset')}</option>
          <option value="30d">{t('history.filters.p30d')}</option>
          <option value="12m">{t('history.filters.p12m')}</option>
          <option value="thisYear">{t('history.filters.pThisYear')}</option>
          <option value="lastYear">{t('history.filters.pLastYear')}</option>
        </select>
        {filtered && (
          <button type="button" className="btn btn-ghost btn-small" onClick={() => setQuery({ subscription: undefined, from: undefined, to: undefined })}>
            <Icon name="x" size={15} /> {t('subs.filters.clear')}
          </button>
        )}
      </div>

      {payments.data && payments.data.length > 0 && (
        <p className="history-total">
          {t('history.total', { count: payments.data.length })} <strong className="amount">{money(total, base)}</strong>
        </p>
      )}

      <section className="panel panel-flush">
        {payments.error ? (
          <ErrorBox message={errorMessage(payments.error, i18n)} onRetry={payments.reload} />
        ) : (
          <PaymentsTable
            payments={payments.data ?? []}
            loading={payments.loading && !payments.data}
            emptyText={filtered ? t('history.emptyFiltered') : t('history.empty')}
            onChanged={(p, id) => payments.setData((prev) => (p ? (prev ?? []).map((x) => (x.id === id ? p : x)) : (prev ?? []).filter((x) => x.id !== id)))}
          />
        )}
      </section>
    </>
  )
}
