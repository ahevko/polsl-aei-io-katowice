// Pomoc: zgłoszenie błędu lub pytania do administratora i lista zgłoszeń.
import { useState } from 'react'
import type { FormEvent } from 'react'
import type { TicketCategory } from '../../api/types'
import { useAuth } from '../../auth/AuthContext'
import { useFeedback } from '../../components/ui/Feedback'
import { Icon } from '../../components/ui/Icon'
import { EmptyState, Field, PageHeader, Spinner } from '../../components/ui/Primitives'
import { useDocumentTitle, useResource } from '../../hooks/useResource'
import { useI18n } from '../../i18n/I18nProvider'
import { errorMessage, fieldError } from '../../lib/errors'

export function SupportPage() {
  const i18n = useI18n()
  const { t, dateTime } = i18n
  const { api } = useAuth()
  const { toast } = useFeedback()
  useDocumentTitle(t('nav.support'))
  const tickets = useResource(() => api.support.mine(), [api])
  const [category, setCategory] = useState<TicketCategory>('QUESTION')
  const [subject, setSubject] = useState('')
  const [message, setMessage] = useState('')
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      const tk = await api.support.create(category, subject, message)
      tickets.setData((prev) => [tk, ...(prev ?? [])])
      setSubject('')
      setMessage('')
      toast(t('support.sent'))
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const list = tickets.data ?? []
  return (
    <>
      <PageHeader title={t('nav.support')} lead={t('support.lead')} />
      <div className="two-col support-grid">
        <form className="panel form" onSubmit={submit}>
          <h2>{t('support.new')}</h2>
          <Field label={t('support.category')}>
            {(id) => (
              <select id={id} value={category} onChange={(e) => setCategory(e.target.value as TicketCategory)}>
                <option value="QUESTION">{t('support.categories.QUESTION')}</option>
                <option value="BUG">{t('support.categories.BUG')}</option>
                <option value="OTHER">{t('support.categories.OTHER')}</option>
              </select>
            )}
          </Field>
          <Field label={t('support.subject')} error={fieldError(error, 'subject', i18n)}>
            {(id, d) => <input id={id} value={subject} onChange={(e) => setSubject(e.target.value)} maxLength={120} required aria-describedby={d} />}
          </Field>
          <Field label={t('support.message')} hint={t('support.messageHint')} error={fieldError(error, 'message', i18n)}>
            {(id, d) => <textarea id={id} value={message} onChange={(e) => setMessage(e.target.value)} maxLength={4000} rows={6} required aria-describedby={d} />}
          </Field>
          {error !== null && !fieldError(error, 'subject', i18n) && !fieldError(error, 'message', i18n) && <p className="field-error">{errorMessage(error, i18n)}</p>}
          <div className="form-actions">
            <button type="submit" className="btn btn-primary" disabled={busy || subject.trim().length < 3 || message.trim().length < 10}>
              <Icon name="message" /> {t('support.send')}
            </button>
          </div>
        </form>
        <section className="panel">
          <h2>{t('support.mine')}</h2>
          {tickets.loading && !tickets.data ? (
            <Spinner />
          ) : list.length === 0 ? (
            <EmptyState icon="message" title={t('support.none')} />
          ) : (
            <ul className="ticket-list">
              {list.map((tk) => (
                <li key={tk.id}>
                  <div className="ticket-head">
                    <strong>{tk.subject}</strong>
                    <span className={`badge ticket-${tk.status.toLowerCase()}`}>{t(`support.status.${tk.status}`)}</span>
                  </div>
                  <span className="muted small">
                    {t(`support.categories.${tk.category}`)}, {dateTime(tk.createdAt)}
                  </span>
                  <p className="ticket-msg">{tk.message}</p>
                  {tk.adminReply && (
                    <div className="ticket-reply">
                      <span className="muted small">{t('support.reply', { date: tk.repliedAt ? dateTime(tk.repliedAt) : '' })}</span>
                      <p>{tk.adminReply}</p>
                    </div>
                  )}
                </li>
              ))}
            </ul>
          )}
        </section>
      </div>
    </>
  )
}
