// Obsługa zgłoszeń użytkowników (pomoc techniczna, błędy).
import { useEffect, useState } from 'react'
import type { Ticket, TicketStatus } from '../../api/types'
import { useAuth } from '../../auth/AuthContext'
import { useFeedback } from '../../components/ui/Feedback'
import { Icon } from '../../components/ui/Icon'
import { EmptyState, ErrorBox, Field, PageHeader, Segmented, Spinner } from '../../components/ui/Primitives'
import { useDocumentTitle, useResource } from '../../hooks/useResource'
import { useI18n } from '../../i18n/I18nProvider'
import { errorMessage } from '../../lib/errors'
import { useRouter } from '../../router/Router'

export function AdminSupportPage() {
  const i18n = useI18n()
  const { t, dateTime } = i18n
  const { api } = useAuth()
  const { toast } = useFeedback()
  const { query, setQuery } = useRouter()
  useDocumentTitle(t('nav.admin.support'))
  const status = (query.get('status') ?? 'OPEN') as TicketStatus | ''
  const tickets = useResource(() => api.admin.tickets(status === ('ALL' as string) ? '' : status), [api, status])
  const [selected, setSelected] = useState<Ticket | null>(null)
  const [reply, setReply] = useState('')
  const [newStatus, setNewStatus] = useState<TicketStatus>('IN_PROGRESS')

  useEffect(() => {
    if (selected) {
      setReply(selected.adminReply)
      setNewStatus(selected.status === 'OPEN' ? 'IN_PROGRESS' : selected.status)
    }
  }, [selected])

  const save = async () => {
    if (!selected) return
    try {
      const updated = await api.admin.answerTicket(selected.id, newStatus, reply)
      tickets.setData((prev) => (prev ?? []).map((x) => (x.id === updated.id ? { ...updated, userEmail: x.userEmail } : x)))
      setSelected(null)
      toast(t('admin.support.saved'))
    } catch (err) {
      toast(errorMessage(err, i18n), 'error')
    }
  }

  const list = tickets.data ?? []
  return (
    <>
      <PageHeader title={t('nav.admin.support')} lead={t('admin.support.lead')} />
      <div className="toolbar">
        <Segmented
          value={status || ('ALL' as TicketStatus)}
          onChange={(v) => {
            setSelected(null)
            setQuery({ status: v })
          }}
          label={t('admin.support.filter')}
          options={[
            { value: 'OPEN', label: t('support.status.OPEN') },
            { value: 'IN_PROGRESS', label: t('support.status.IN_PROGRESS') },
            { value: 'RESOLVED', label: t('support.status.RESOLVED') },
            { value: 'ALL' as TicketStatus, label: t('admin.support.all') },
          ]}
        />
      </div>
      {tickets.error ? (
        <ErrorBox message={errorMessage(tickets.error, i18n)} onRetry={tickets.reload} />
      ) : tickets.loading && !tickets.data ? (
        <Spinner />
      ) : list.length === 0 ? (
        <div className="panel">
          <EmptyState icon="inbox" title={t('admin.support.none')} />
        </div>
      ) : (
        <div className="split">
          <ul className="ticket-list ticket-pick" aria-label={t('nav.admin.support')}>
            {list.map((tk) => (
              <li key={tk.id} className={selected?.id === tk.id ? 'selected' : ''}>
                <button type="button" onClick={() => setSelected(tk)}>
                  <div className="ticket-head">
                    <strong>{tk.subject}</strong>
                    <span className={`badge ticket-${tk.status.toLowerCase()}`}>{t(`support.status.${tk.status}`)}</span>
                  </div>
                  <span className="muted small">
                    {t(`support.categories.${tk.category}`)}, {dateTime(tk.createdAt)}
                  </span>
                </button>
              </li>
            ))}
          </ul>
          <section className="panel ticket-detail">
            {!selected ? (
              <p className="muted">{t('admin.support.pick')}</p>
            ) : (
              <>
                <h2>{selected.subject}</h2>
                <p className="muted small">
                  {selected.userEmail && selected.userEmail} {dateTime(selected.createdAt)}
                </p>
                <p className="ticket-msg">{selected.message}</p>
                <Field label={t('admin.support.reply')} hint={t('admin.support.replyHint')}>
                  {(id, d) => <textarea id={id} rows={5} value={reply} maxLength={4000} onChange={(e) => setReply(e.target.value)} aria-describedby={d} />}
                </Field>
                <Field label={t('admin.support.status')}>
                  {(id) => (
                    <select id={id} value={newStatus} onChange={(e) => setNewStatus(e.target.value as TicketStatus)}>
                      <option value="OPEN">{t('support.status.OPEN')}</option>
                      <option value="IN_PROGRESS">{t('support.status.IN_PROGRESS')}</option>
                      <option value="RESOLVED">{t('support.status.RESOLVED')}</option>
                    </select>
                  )}
                </Field>
                <div className="form-actions">
                  <button type="button" className="btn" onClick={() => setSelected(null)}>
                    {t('common.cancel')}
                  </button>
                  <button type="button" className="btn btn-primary" onClick={save}>
                    <Icon name="check" /> {t('admin.support.save')}
                  </button>
                </div>
              </>
            )}
          </section>
        </div>
      )}
    </>
  )
}
