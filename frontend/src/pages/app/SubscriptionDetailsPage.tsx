// Szczegóły subskrypcji: dane, najbliższe terminy, suma wydatków i historia
// płatności tej usługi (z edycją wpisów). Przy subskrypcji
// współdzielonej - uczestnicy ze statusami i udział zalogowanej osoby.
import { useMemo, useState } from 'react'
import type { Payment, Subscription } from '../../api/types'
import { useAuth } from '../../auth/AuthContext'
import { PaymentsTable } from '../../components/payments/PaymentsTable'
import { Invitations } from '../../components/subscriptions/Invitations'
import { MembersList, MemberStatusBadge } from '../../components/subscriptions/Sharing'
import { useSubscriptionActions } from '../../components/subscriptions/useSubscriptionActions'
import { useFeedback } from '../../components/ui/Feedback'
import { Icon } from '../../components/ui/Icon'
import { Amount, ErrorBox, PageHeader, ServiceAvatar, Spinner, StatusBadge, cssVars } from '../../components/ui/Primitives'
import { useDictionaries } from '../../hooks/useDictionaries'
import { useDocumentTitle, useResource } from '../../hooks/useResource'
import { useI18n } from '../../i18n/I18nProvider'
import { errorMessage } from '../../lib/errors'
import { toISODate } from '../../lib/format'
import { Link, useRouter } from '../../router/Router'
import { CategoryTags, DueLabel } from './SubscriptionsPage'

export function SubscriptionDetailsPage({ id }: { id: string }) {
  const i18n = useI18n()
  const { t, money, date } = i18n
  const { api } = useAuth()
  const { navigate } = useRouter()
  const { categoryName, categoryColor } = useDictionaries()
  const sub = useResource(() => api.subscriptions.get(id), [api, id])
  const payments = useResource(() => api.payments.list({ subscriptionId: id }), [api, id])
  const upcoming = useResource(() => {
    const from = new Date()
    const to = new Date(from.getFullYear(), from.getMonth() + 3, from.getDate())
    return api.analytics.calendar(toISODate(from), toISODate(to))
  }, [api, id])
  const actions = useSubscriptionActions((updated) => {
    if (updated) sub.setData(updated)
    else navigate('/panel/subscriptions')
  })
  useDocumentTitle(sub.data?.name ?? t('nav.subscriptions'))

  const totals = useMemo(() => {
    const list = payments.data ?? []
    const sum = list.reduce((s, p) => s + p.converted.amount, 0)
    const first = list.length ? list[list.length - 1].date : null
    return { sum, count: list.length, first, currency: list[0]?.converted.currency }
  }, [payments.data])

  if (sub.loading && !sub.data) return <Spinner />
  if (sub.error || !sub.data) return <ErrorBox message={errorMessage(sub.error, i18n)} />
  const s = sub.data
  const owner = s.role === 'OWNER'
  const next = (upcoming.data?.payments ?? []).filter((o) => o.subscriptionId === id).slice(0, 4)

  return (
    <>
      <PageHeader
        title={s.typeName ? `${s.name} · ${s.typeName}` : s.name}
        back={
          <Link to="/panel/subscriptions" className="back-link">
            <Icon name="arrowLeft" size={16} /> {t('subs.backToList')}
          </Link>
        }
        lead={
          <span className="details-lead">
            <StatusBadge status={s.status} /> {!owner && s.myStatus && <MemberStatusBadge status={s.myStatus} />} <CategoryTags ids={s.categoryIds} name={categoryName} color={categoryColor} />
          </span>
        }
        actions={
          <>
            {s.canEdit && (
              <Link to={`/panel/subscriptions/${s.id}/edit`} className="btn btn-primary">
                <Icon name="edit" /> {t('subs.actions.edit')}
              </Link>
            )}
            {s.canEdit &&
              (s.status === 'ACTIVE' ? (
                <button type="button" className="btn" onClick={() => actions.pause(s)}>
                  <Icon name="pause" /> {t('subs.actions.pause')}
                </button>
              ) : (
                <button type="button" className="btn" onClick={() => actions.resume(s)}>
                  <Icon name="play" /> {t('subs.actions.resume')}
                </button>
              ))}
            <button type="button" className="btn" onClick={() => actions.duplicate(s)}>
              <Icon name="copy" /> {t('subs.actions.duplicate')}
            </button>
            {owner ? (
              <button type="button" className="btn btn-danger-ghost" onClick={() => void actions.remove(s)}>
                <Icon name="trash" /> {t('subs.actions.delete')}
              </button>
            ) : (
              s.myStatus === 'ACCEPTED' && (
                <button type="button" className="btn btn-danger-ghost" onClick={() => void actions.leave(s)}>
                  <Icon name="logout" /> {t('sharing.leave')}
                </button>
              )
            )}
          </>
        }
      />

      {!owner && s.myStatus === 'PENDING' && <Invitations items={[s]} onChanged={(u) => sub.setData(u)} />}

      <div className="details-grid">
        <section className="panel details-card">
          <div className="details-id">
            <ServiceAvatar name={s.name} size={56} muted={s.status === 'PAUSED'} />
            <div>
              <Amount value={s.price} className="details-price" />
              <span className="muted">{t(`cycle.${s.cycle}`)}</span>
            </div>
          </div>
          <dl className="facts">
            <div>
              <dt>{t('subs.details.monthly')}</dt>
              <dd>
                <Amount value={s.monthlyCost} />
                {s.shared && (
                  <span className="muted small">
                    {' '}
                    ({t('sharing.mine')}: {money(s.myMonthlyCost.amount, s.myMonthlyCost.currency)})
                  </span>
                )}
              </dd>
            </div>
            {s.shared && (
              <div>
                <dt>{t('sharing.myShare')}</dt>
                <dd>
                  <Amount value={s.myPrice} /> <span className="muted small">({s.myShare}%)</span>
                </dd>
              </div>
            )}
            <div>
              <dt>{t('subs.details.next')}</dt>
              <dd>{s.status === 'ACTIVE' ? <DueLabel date={s.nextPaymentDate} /> : t('subs.details.pausedNoPayments')}</dd>
            </div>
            <div>
              <dt>{t('subs.details.spent')}</dt>
              <dd>
                {totals.currency ? <span className="amount">{money(totals.sum, totals.currency)}</span> : '-'}
                <span className="muted small"> {t('subs.details.payments', { count: totals.count })}</span>
              </dd>
            </div>
            <div>
              <dt>{t('subs.details.since')}</dt>
              <dd>{totals.first ? date(totals.first) : date(s.createdAt)}</dd>
            </div>
            {s.url && (
              <div>
                <dt>{t('subs.details.url')}</dt>
                <dd>
                  <a href={s.url} target="_blank" rel="noopener noreferrer nofollow">
                    {s.url.replace(/^https?:\/\//, '')} <Icon name="external" size={13} />
                  </a>
                </dd>
              </div>
            )}
          </dl>
          {s.notes && (
            <div className="notes">
              <h3>{t('form.notes')}</h3>
              <p>{s.notes}</p>
            </div>
          )}
        </section>

        {s.shared && (
          <section className="panel">
            <div className="panel-head">
              <h2>{t('sharing.members')}</h2>
            </div>
            <MembersList s={s} />
            {!owner && s.myStatus === 'ACCEPTED' && <MyCategories s={s} onSaved={(u) => sub.setData(u)} />}
          </section>
        )}

        <section className="panel">
          <div className="panel-head">
            <h2>{t('subs.details.upcoming')}</h2>
          </div>
          {s.status !== 'ACTIVE' ? (
            <p className="muted">{t('subs.details.pausedNoPayments')}</p>
          ) : next.length === 0 ? (
            <p className="muted">{t('dashboard.upcoming.none')}</p>
          ) : (
            <ul className="date-list">
              {next.map((o) => (
                <li key={o.date}>
                  <DueLabel date={o.date} />
                  <Amount value={o.amount} />
                </li>
              ))}
            </ul>
          )}
        </section>
      </div>

      <section className="panel">
        <div className="panel-head">
          <h2>{t('subs.details.history')}</h2>
          <div className="panel-tools">
            <a className="btn btn-small" href={api.payments.exportUrl({ subscriptionId: id })} download>
              <Icon name="download" /> {t('history.export')}
            </a>
          </div>
        </div>
        {payments.error ? (
          <ErrorBox message={errorMessage(payments.error, i18n)} onRetry={payments.reload} />
        ) : (
          <PaymentsTable
            payments={payments.data ?? []}
            loading={payments.loading && !payments.data}
            hideName
            emptyText={t('subs.details.noHistory')}
            onChanged={(p: Payment | null, pid: string) =>
              payments.setData((prev) => (p ? (prev ?? []).map((x) => (x.id === pid ? p : x)) : (prev ?? []).filter((x) => x.id !== pid)))
            }
          />
        )}
      </section>
      {actions.resumeDialog}
    </>
  )
}

/** Kategorie uczestnika - wpływają tylko na jego własne wykresy. */
function MyCategories({ s, onSaved }: { s: Subscription; onSaved: (s: Subscription) => void }) {
  const i18n = useI18n()
  const { t } = i18n
  const { api } = useAuth()
  const { toast } = useFeedback()
  const { categories, categoryName, categoryColor } = useDictionaries()
  const [ids, setIds] = useState(s.categoryIds)
  const [busy, setBusy] = useState(false)
  const dirty = ids.join() !== s.categoryIds.join()
  const save = async () => {
    setBusy(true)
    try {
      onSaved(await api.subscriptions.setCategories(s.id, ids))
      toast(t('sharing.categoriesSaved'))
    } catch (err) {
      toast(errorMessage(err, i18n), 'error')
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="my-categories">
      <h3>{t('sharing.myCategories')}</h3>
      <p className="field-hint">{t('sharing.myCategoriesHint')}</p>
      <div className="chips" role="group" aria-label={t('sharing.myCategories')}>
        {categories.map((c) => (
          <button
            key={c.id}
            type="button"
            className={ids.includes(c.id) ? 'chip selected' : 'chip'}
            aria-pressed={ids.includes(c.id)}
            onClick={() => setIds((x) => (x.includes(c.id) ? x.filter((y) => y !== c.id) : [...x, c.id]))}
            style={cssVars({ '--chip-color': categoryColor(c.id) })}
          >
            <i className="chip-dot" aria-hidden="true" />
            {categoryName(c.id)}
          </button>
        ))}
      </div>
      {dirty && (
        <button type="button" className="btn btn-small btn-primary" disabled={busy} onClick={save}>
          {t('common.save')}
        </button>
      )}
    </div>
  )
}
