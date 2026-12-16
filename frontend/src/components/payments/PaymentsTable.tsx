// Tabela historii płatności z edycją wpisu (UC "Edycja płatności")
// i usuwaniem błędnych wpisów; stronicowanie po 25 pozycji.
import { useEffect, useState } from 'react'
import type { Payment } from '../../api/types'
import { useAuth } from '../../auth/AuthContext'
import { useI18n } from '../../i18n/I18nProvider'
import { errorMessage } from '../../lib/errors'
import { todayISO } from '../../lib/format'
import { useFeedback } from '../ui/Feedback'
import { Icon } from '../ui/Icon'
import { MoneyInput } from '../ui/Inputs'
import { Amount, EmptyState, Pagination, ServiceAvatar, Spinner } from '../ui/Primitives'
import { Link } from '../../router/Router'

const PER_PAGE = 25

interface Props {
  payments: Payment[]
  loading?: boolean
  hideName?: boolean
  emptyText: string
  onChanged: (p: Payment | null, id: string) => void
}

export function PaymentsTable({ payments, loading, hideName, emptyText, onChanged }: Props) {
  const i18n = useI18n()
  const { t, date, money } = i18n
  const { api } = useAuth()
  const { toast, confirm } = useFeedback()
  const [page, setPage] = useState(1)
  const [editing, setEditing] = useState<string | null>(null)
  const [draft, setDraft] = useState<{ amount: number | null; date: string }>({ amount: null, date: '' })
  const pages = Math.max(1, Math.ceil(payments.length / PER_PAGE))

  useEffect(() => {
    if (page > pages) setPage(pages)
  }, [page, pages])

  if (loading) return <Spinner />
  if (payments.length === 0) return <EmptyState icon="receipt" title={emptyText} />

  const visible = payments.slice((page - 1) * PER_PAGE, page * PER_PAGE)

  const save = async (p: Payment) => {
    if (draft.amount === null) return
    try {
      const updated = await api.payments.update(p.id, draft.amount, draft.date)
      onChanged(updated, p.id)
      setEditing(null)
      toast(t('history.toast.saved'))
    } catch (err) {
      toast(errorMessage(err, i18n), 'error')
    }
  }

  const remove = async (p: Payment) => {
    const ok = await confirm({
      title: t('history.delete.title'),
      body: t('history.delete.text', { name: p.subscriptionName, date: date(p.date) }),
      confirmLabel: t('history.delete.confirm'),
      danger: true,
    })
    if (!ok) return
    try {
      await api.payments.remove(p.id)
      onChanged(null, p.id)
      toast(t('history.toast.deleted'))
    } catch (err) {
      toast(errorMessage(err, i18n), 'error')
    }
  }

  return (
    <>
      <div className="table-wrap">
        <table className="table">
          <thead>
            <tr>
              <th scope="col">{t('history.cols.date')}</th>
              {!hideName && <th scope="col">{t('history.cols.subscription')}</th>}
              <th scope="col" className="num">
                {t('history.cols.amount')}
              </th>
              <th scope="col" className="num">
                {t('history.cols.converted')}
              </th>
              <th scope="col">{t('history.cols.source')}</th>
              <th scope="col">
                <span className="sr-only">{t('subs.cols.actions')}</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {visible.map((p) =>
              editing === p.id ? (
                <tr key={p.id} className="editing">
                  <td>
                    <input type="date" value={draft.date} max={todayISO()} onChange={(e) => setDraft((d) => ({ ...d, date: e.target.value }))} aria-label={t('history.cols.date')} />
                  </td>
                  {!hideName && <td>{p.subscriptionName}</td>}
                  <td className="num">
                    <MoneyInput value={draft.amount} onChange={(v) => setDraft((d) => ({ ...d, amount: v }))} currency={p.amount.currency} />
                  </td>
                  <td colSpan={2} className="muted small">
                    {t('history.editHint')}
                  </td>
                  <td className="actions-cell">
                    <button type="button" className="btn btn-primary btn-small" onClick={() => save(p)} disabled={draft.amount === null || !draft.date}>
                      {t('common.save')}
                    </button>
                    <button type="button" className="btn btn-small" onClick={() => setEditing(null)}>
                      {t('common.cancel')}
                    </button>
                  </td>
                </tr>
              ) : (
                <tr key={p.id}>
                  <td>{date(p.date)}</td>
                  {!hideName && (
                    <td>
                      <div className="cell-name">
                        <ServiceAvatar name={p.subscriptionName} size={26} />
                        <Link to={`/panel/subscriptions/${p.subscriptionId}`}>{p.subscriptionName}</Link>
                      </div>
                    </td>
                  )}
                  <td className="num">
                    <Amount value={p.amount} />
                    {p.share > 0 && p.share < 100 && (
                      <span className="muted small share-note">{t('history.shareOf', { share: p.share, total: money(p.total.amount, p.total.currency) })}</span>
                    )}
                  </td>
                  <td className="num">{p.converted.currency !== p.amount.currency ? <Amount value={p.converted} /> : <span className="muted">-</span>}</td>
                  <td>
                    <span className={`badge source-${p.source.toLowerCase()}`}>{t(`history.source.${p.source}`)}</span>
                  </td>
                  <td className="actions-cell">
                    <button
                      type="button"
                      className="icon-btn"
                      aria-label={t('history.edit')}
                      title={t('history.edit')}
                      onClick={() => {
                        setEditing(p.id)
                        setDraft({ amount: p.amount.amount, date: p.date })
                      }}
                    >
                      <Icon name="edit" />
                    </button>
                    <button type="button" className="icon-btn danger" aria-label={t('history.delete.confirm')} title={t('history.delete.confirm')} onClick={() => remove(p)}>
                      <Icon name="trash" />
                    </button>
                  </td>
                </tr>
              ),
            )}
          </tbody>
        </table>
      </div>
      <Pagination page={page} pages={pages} onPage={setPage} />
    </>
  )
}
