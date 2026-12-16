// Analiza wydatków (UC "Analizuj wydatki (statystyki i wykresy)", extend:
// "Zmień okres analizy", include: "Grupuj wydatki według kategorii",
// "Generuj raport graficzny", "Przelicz kwoty na walutę użytkownika").
import { CoverToggle, useCoverOpen } from '../../components/subscriptions/CoverToggle'
import { useAuth } from '../../auth/AuthContext'
import { BarChart, DonutChart } from '../../components/charts/Charts'
import { useFeedback } from '../../components/ui/Feedback'
import { Icon } from '../../components/ui/Icon'
import { ErrorBox, PageHeader, Spinner } from '../../components/ui/Primitives'
import { useDictionaries } from '../../hooks/useDictionaries'
import { useDocumentTitle, useResource } from '../../hooks/useResource'
import { useI18n } from '../../i18n/I18nProvider'
import { errorMessage } from '../../lib/errors'
import { monthISO } from '../../lib/format'
import { useRouter } from '../../router/Router'

type PresetKey = 'last3' | 'last6' | 'last12' | 'thisYear' | 'next6' | 'around'

const PRESETS: Record<PresetKey, () => [string, string]> = {
  last3: () => [monthISO(-2), monthISO(0)],
  last6: () => [monthISO(-5), monthISO(0)],
  last12: () => [monthISO(-11), monthISO(0)],
  thisYear: () => [`${new Date().getFullYear()}-01`, `${new Date().getFullYear()}-12`],
  next6: () => [monthISO(0), monthISO(5)],
  around: () => [monthISO(-5), monthISO(6)],
}

export function AnalyticsPage() {
  const i18n = useI18n()
  const { t, money, month: fmtMonth, currencyName } = i18n
  const { api, user, setUser } = useAuth()
  const { toast } = useFeedback()
  const { query, setQuery } = useRouter()
  const { currencies, categoryName, categoryColor } = useDictionaries()
  useDocumentTitle(t('nav.analytics'))

  const preset = (query.get('period') as PresetKey | null) ?? (query.get('from') ? null : 'around')
  const [from, to] = preset && PRESETS[preset] ? PRESETS[preset]() : [query.get('from') ?? monthISO(-5), query.get('to') ?? monthISO(6)]
  const [cover, setCover] = useCoverOpen()
  const report = useResource(() => api.analytics.report(from, to, cover), [api, from, to, cover, user?.baseCurrency])
  const open = useResource(() => api.analytics.summary(false).then((x) => x.openShares), [api])

  const setCurrency = async (code: string) => {
    try {
      setUser(await api.account.updateSettings({ baseCurrency: code }))
      toast(t('analytics.currencyChanged', { currency: code }))
    } catch (err) {
      toast(errorMessage(err, i18n), 'error')
    }
  }

  const r = report.data
  const months = r?.months ?? []
  const avg = months.length ? (r?.total.amount ?? 0) / months.length : 0
  const peak = months.reduce((best, m) => (m.total.amount > (best?.total.amount ?? -1) ? m : best), months[0])
  const hasProjection = months.some((m) => m.projected)

  return (
    <>
      <PageHeader
        title={t('nav.analytics')}
        lead={t('analytics.lead')}
        actions={
          <button type="button" className="btn" onClick={() => window.print()}>
            <Icon name="file" /> {t('analytics.print')}
          </button>
        }
      />

      <div className="toolbar period-bar">
        <CoverToggle cover={cover} onChange={setCover} open={open.data ?? undefined} />
        <label className="inline-field">
          <span>{t('analytics.period')}</span>
          <select value={preset ?? 'custom'} onChange={(e) => (e.target.value === 'custom' ? setQuery({ period: undefined, from, to }) : setQuery({ period: e.target.value, from: undefined, to: undefined }))}>
            <option value="around">{t('analytics.presets.around')}</option>
            <option value="last3">{t('analytics.presets.last3')}</option>
            <option value="last6">{t('analytics.presets.last6')}</option>
            <option value="last12">{t('analytics.presets.last12')}</option>
            <option value="thisYear">{t('analytics.presets.thisYear')}</option>
            <option value="next6">{t('analytics.presets.next6')}</option>
            <option value="custom">{t('analytics.presets.custom')}</option>
          </select>
        </label>
        <label className="inline-field">
          <span>{t('analytics.from')}</span>
          <input type="month" value={from} max={to} onChange={(e) => e.target.value && setQuery({ period: undefined, from: e.target.value, to })} />
        </label>
        <label className="inline-field">
          <span>{t('analytics.to')}</span>
          <input type="month" value={to} min={from} onChange={(e) => e.target.value && setQuery({ period: undefined, from, to: e.target.value })} />
        </label>
        <label className="inline-field toolbar-end">
          <span>{t('analytics.currency')}</span>
          <select value={user?.baseCurrency ?? 'PLN'} onChange={(e) => void setCurrency(e.target.value)}>
            {currencies.map((c) => (
              <option key={c.code} value={c.code}>
                {c.code} - {currencyName(c.code)}
              </option>
            ))}
          </select>
        </label>
      </div>

      {report.error ? (
        <ErrorBox message={errorMessage(report.error, i18n)} onRetry={report.reload} />
      ) : !r ? (
        <Spinner />
      ) : (
        <div className={report.loading ? 'is-loading' : ''}>
          <h2 className="print-only">
            {t('analytics.printTitle', { from: fmtMonth(r.from, true), to: fmtMonth(r.to, true) })}
          </h2>
          <section className="stat-row">
            <div className="stat">
              <span className="stat-label">{t('analytics.stats.total')}</span>
              <span className="stat-value amount">{money(r.total.amount, r.baseCurrency)}</span>
              <span className="stat-note">
                {fmtMonth(r.from)} - {fmtMonth(r.to)}
              </span>
            </div>
            <div className="stat">
              <span className="stat-label">{t('analytics.stats.average')}</span>
              <span className="stat-value amount">{money(avg, r.baseCurrency)}</span>
            </div>
            <div className="stat">
              <span className="stat-label">{t('analytics.stats.peak')}</span>
              <span className="stat-value amount">{peak ? money(peak.total.amount, r.baseCurrency) : '-'}</span>
              {peak && <span className="stat-note">{fmtMonth(peak.month, true)}</span>}
            </div>
            <div className="stat">
              <span className="stat-label">{t('analytics.stats.topCategory')}</span>
              <span className="stat-value stat-text">{r.byCategory[0] ? categoryName(r.byCategory[0].categoryId) : '-'}</span>
            </div>
          </section>

          <section className="panel">
            <div className="panel-head">
              <h2>{t('analytics.monthly.title')}</h2>
            </div>
            <BarChart
              title={t('analytics.monthly.title')}
              currency={r.baseCurrency}
              legend={
                hasProjection ? (
                  <>
                    <span>
                      <i className="swatch swatch-bar" /> {t('analytics.monthly.actual')}
                    </span>
                    <span>
                      <i className="swatch swatch-projected" /> {t('analytics.monthly.projected')}
                    </span>
                  </>
                ) : undefined
              }
              data={months.map((m) => ({ key: m.month, label: fmtMonth(m.month), title: fmtMonth(m.month, true), value: m.total.amount, muted: m.projected }))}
            />
            {hasProjection && <p className="muted small">{t('analytics.monthly.note')}</p>}
          </section>

          <div className="two-col">
            <section className="panel">
              <div className="panel-head">
                <h2>{t('analytics.categories.title')}</h2>
              </div>
              {r.byCategory.length === 0 ? (
                <p className="muted">{t('analytics.empty')}</p>
              ) : (
                <DonutChart
                  title={t('analytics.categories.title')}
                  currency={r.baseCurrency}
                  centerLabel={t('analytics.categories.center')}
                  data={r.byCategory.map((c) => ({ key: c.categoryId, label: categoryName(c.categoryId), value: c.monthly.amount, color: categoryColor(c.categoryId) }))}
                />
              )}
              <p className="muted small">{t('analytics.categories.note')}</p>
            </section>
            <section className="panel">
              <div className="panel-head">
                <h2>{t('analytics.subscriptions.title')}</h2>
              </div>
              {r.bySubscription.length === 0 ? (
                <p className="muted">{t('analytics.empty')}</p>
              ) : (
                <table className="table table-compact">
                  <thead>
                    <tr>
                      <th scope="col">{t('history.cols.subscription')}</th>
                      <th scope="col" className="num">
                        {t('analytics.subscriptions.sum')}
                      </th>
                      <th scope="col" className="num">
                        {t('analytics.subscriptions.share')}
                      </th>
                    </tr>
                  </thead>
                  <tbody>
                    {r.bySubscription.map((s) => (
                      <tr key={s.subscriptionId}>
                        <td>{s.name}</td>
                        <td className="num amount">{money(s.amount.amount, s.amount.currency)}</td>
                        <td className="num">{r.total.amount > 0 ? i18n.number((s.amount.amount / r.total.amount) * 100, 1) : 0}%</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </section>
          </div>
          <details className="panel data-table">
            <summary>{t('analytics.table')}</summary>
            <table className="table table-compact">
              <thead>
                <tr>
                  <th scope="col">{t('analytics.month')}</th>
                  <th scope="col" className="num">
                    {t('analytics.subscriptions.sum')}
                  </th>
                  <th scope="col">{t('analytics.kind')}</th>
                </tr>
              </thead>
              <tbody>
                {months.map((m) => (
                  <tr key={m.month}>
                    <td>{fmtMonth(m.month, true)}</td>
                    <td className="num amount">{money(m.total.amount, r.baseCurrency)}</td>
                    <td>{m.projected ? t('analytics.monthly.projected') : t('analytics.monthly.actual')}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </details>
        </div>
      )}
    </>
  )
}
