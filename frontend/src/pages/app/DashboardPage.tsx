// Pulpit użytkownika: miesięczny "rachunek" za subskrypcje, najbliższe
// płatności, struktura kosztów i budżet (UC "Analizuj wydatki").
import { useAuth } from '../../auth/AuthContext'
import { BudgetBar, DonutChart } from '../../components/charts/Charts'
import { CoverToggle, useCoverOpen } from '../../components/subscriptions/CoverToggle'
import { isVisible } from '../../components/subscriptions/Invitations'
import { Icon } from '../../components/ui/Icon'
import { Amount, EmptyState, ErrorBox, PageHeader, ServiceAvatar, Spinner } from '../../components/ui/Primitives'
import { useDictionaries } from '../../hooks/useDictionaries'
import { useDocumentTitle, useResource } from '../../hooks/useResource'
import { useI18n } from '../../i18n/I18nProvider'
import { errorMessage } from '../../lib/errors'
import { daysUntil } from '../../lib/format'
import { Link, useRouter } from '../../router/Router'
import { DueLabel } from './SubscriptionsPage'

export function DashboardPage() {
  const i18n = useI18n()
  const { t, money } = i18n
  const { api, user } = useAuth()
  const { query } = useRouter()
  const { categoryName, categoryColor } = useDictionaries()
  useDocumentTitle(t('nav.dashboard'))
  const [cover, setCover] = useCoverOpen()
  const summary = useResource(() => api.analytics.summary(cover), [api, cover])
  const subs = useResource(() => api.subscriptions.list({ status: 'ACTIVE', sort: 'cost', order: 'desc' }), [api])

  if ((summary.loading && !summary.data) || (subs.loading && !subs.data)) return <Spinner />
  if (summary.error || !summary.data || subs.error) {
    return (
      <ErrorBox
        message={errorMessage(summary.error ?? subs.error, i18n)}
        onRetry={() => {
          void summary.reload()
          void subs.reload()
        }}
      />
    )
  }
  const s = summary.data
  const billItems = (subs.data ?? []).filter(isVisible)
  const cur = s.baseCurrency
  const welcome = query.get('welcome') === '1'
  const empty = s.activeSubscriptions === 0 && s.pausedSubscriptions === 0

  return (
    <>
      <PageHeader
        title={welcome ? t('dashboard.welcomeTitle') : t('dashboard.title')}
        lead={t('dashboard.lead', { currency: cur })}
        actions={
          <Link to="/panel/subscriptions/new" className="btn btn-primary">
            <Icon name="plus" /> {t('subs.add')}
          </Link>
        }
      />

      {s.pendingInvitations > 0 && (
        <div className="alert alert-info" role="status">
          <Icon name="users" />
          <span>{t('sharing.invitations.notice', { count: s.pendingInvitations })}</span>
          <Link to="/panel/subscriptions" className="btn btn-small">
            {t('sharing.invitations.review')}
          </Link>
        </div>
      )}
      <CoverToggle cover={cover} onChange={setCover} open={s.openShares} />

      {empty ? (
        <div className="panel">
          <EmptyState
            icon="layers"
            title={t('dashboard.empty.title')}
            text={t('dashboard.empty.text')}
            action={
              <Link to="/panel/subscriptions/new" className="btn btn-primary">
                <Icon name="plus" /> {t('dashboard.empty.cta')}
              </Link>
            }
          />
        </div>
      ) : (
        <>
          <section className="stat-row" aria-label={t('dashboard.statsLabel')}>
            <div className="stat">
              <span className="stat-label">{t('dashboard.stats.monthly')}</span>
              <Amount value={s.monthlyTotal} className="stat-value" />
            </div>
            <div className="stat">
              <span className="stat-label">{t('dashboard.stats.yearly')}</span>
              <Amount value={s.yearlyTotal} className="stat-value" />
            </div>
            <div className="stat">
              <span className="stat-label">{t('dashboard.stats.next30')}</span>
              <Amount value={s.next30Days} className="stat-value" />
            </div>
            <div className="stat">
              <span className="stat-label">{t('dashboard.stats.active')}</span>
              <span className="stat-value">{s.activeSubscriptions}</span>
              {s.pausedSubscriptions > 0 && <span className="stat-note">{t('dashboard.stats.paused', { count: s.pausedSubscriptions })}</span>}
            </div>
          </section>

          <div className="dash-grid">
            <section className="receipt receipt-app" aria-labelledby="bill-title">
              <div className="receipt-head">
                <span id="bill-title">{t('dashboard.bill.title')}</span>
                <span className="receipt-sub">{t('dashboard.bill.subtitle')}</span>
              </div>
              <ul className="receipt-lines">
                {billItems.slice(0, 8).map((x) => (
                  <li key={x.id}>
                    <Link to={`/panel/subscriptions/${x.id}`} className="receipt-name">
                      {x.name}
                    </Link>
                    <span className="receipt-dots" aria-hidden="true" />
                    <span className="receipt-amount amount">{money(x.myMonthlyCost.amount, x.myMonthlyCost.currency)}</span>
                  </li>
                ))}
              </ul>
              {billItems.length > 8 && (
                <Link to="/panel/subscriptions?status=ACTIVE&sort=cost&order=desc" className="receipt-more">
                  {t('dashboard.bill.more', { count: billItems.length - 8 })}
                </Link>
              )}
              <div className="receipt-total">
                <span>{t('dashboard.bill.total')}</span>
                <strong className="amount">{money(s.monthlyTotal.amount, cur)}</strong>
              </div>
              <p className="receipt-monthly">{t('dashboard.bill.note')}</p>
              {s.budget.amount > 0 ? (
                <BudgetBar used={s.monthlyTotal.amount} budget={s.budget.amount} currency={cur} />
              ) : (
                <Link to="/panel/settings?tab=profile" className="receipt-more">
                  <Icon name="target" size={15} /> {t('dashboard.budget.set')}
                </Link>
              )}
            </section>

            <section className="panel" aria-labelledby="upcoming-title">
              <div className="panel-head">
                <h2 id="upcoming-title">{t('dashboard.upcoming.title')}</h2>
                <Link to="/panel/calendar" className="link-more">
                  {t('dashboard.upcoming.calendar')}
                </Link>
              </div>
              {s.upcoming.length === 0 ? (
                <p className="muted">{t('dashboard.upcoming.none')}</p>
              ) : (
                <ul className="upcoming">
                  {s.upcoming.slice(0, 7).map((o) => (
                    <li key={`${o.subscriptionId}-${o.date}`} className={daysUntil(o.date) <= 3 ? 'soon' : ''}>
                      <ServiceAvatar name={o.name} size={34} />
                      <div className="upcoming-main">
                        <Link to={`/panel/subscriptions/${o.subscriptionId}`}>{o.name}</Link>
                        <DueLabel date={o.date} />
                      </div>
                      <Amount value={o.amount} />
                    </li>
                  ))}
                </ul>
              )}
            </section>

            <section className="panel" aria-labelledby="cat-title">
              <div className="panel-head">
                <h2 id="cat-title">{t('dashboard.categories.title')}</h2>
                <Link to="/panel/analytics" className="link-more">
                  {t('dashboard.categories.analytics')}
                </Link>
              </div>
              <DonutChart
                title={t('dashboard.categories.title')}
                currency={cur}
                centerLabel={t('dashboard.categories.center')}
                data={s.byCategory.map((c) => ({ key: c.categoryId, label: categoryName(c.categoryId), value: c.monthly.amount, color: categoryColor(c.categoryId) }))}
              />
            </section>

            <section className="panel" aria-labelledby="top-title">
              <div className="panel-head">
                <h2 id="top-title">{t('dashboard.top.title')}</h2>
              </div>
              <ol className="top-list">
                {s.topSubscriptions.map((x) => {
                  const share = s.monthlyTotal.amount > 0 ? (x.amount.amount / s.monthlyTotal.amount) * 100 : 0
                  return (
                    <li key={x.subscriptionId}>
                      <Link to={`/panel/subscriptions/${x.subscriptionId}`}>{x.name}</Link>
                      <span className="top-bar" aria-hidden="true">
                        <span style={{ width: `${share}%` }} />
                      </span>
                      <Amount value={x.amount} />
                    </li>
                  )
                })}
              </ol>
              <p className="muted small">{t('dashboard.top.note')}</p>
            </section>
          </div>
          {user && user.baseCurrency !== 'PLN' && <p className="muted small">{t('dashboard.currencyNote', { currency: user.baseCurrency })}</p>}
        </>
      )}
    </>
  )
}
