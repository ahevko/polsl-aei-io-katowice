// Demonstracja procesu w tle (aktor „Czas (harmonogram)”): ręczne uruchomienie
// Workera dla wybranej daty oraz podgląd skrzynki symulatora e-mail.
import { useCallback, useEffect, useState } from 'react'
import { useAuth } from '../auth/AuthContext'
import { formatDate, todayISO } from '../types'
import type { EmailMessage, WorkerReport } from '../types'

export function NotificationsPage() {
  const { api } = useAuth()
  const [date, setDate] = useState(todayISO())
  const [report, setReport] = useState<WorkerReport | null>(null)
  const [outbox, setOutbox] = useState<EmailMessage[]>([])
  const [error, setError] = useState<string | null>(null)

  const loadOutbox = useCallback(() => {
    api.dev.outbox().then(setOutbox).catch(() => setError('Nie udało się pobrać skrzynki'))
  }, [api])

  useEffect(loadOutbox, [loadOutbox])

  async function runWorker() {
    setError(null)
    try {
      setReport(await api.dev.runWorker(date))
      loadOutbox()
    } catch {
      setError('Uruchomienie Workera nie powiodło się')
    }
  }

  return (
    <section>
      <header className="page-header">
        <h1>Powiadomienia</h1>
      </header>
      <div className="card">
        <h2>Worker – rozliczanie cykli płatności</h2>
        <p className="muted">
          W systemie Worker uruchamia się automatycznie (harmonogram). Na potrzeby demonstracji można go wywołać dla dowolnej daty: zapisze płatności
          przypadające do tego dnia i wyśle przypomnienia na 3 dni i 1 dzień przed terminem.
        </p>
        <div className="inline-form">
          <input type="date" value={date} onChange={(e) => setDate(e.target.value)} />
          <button className="primary" onClick={runWorker}>
            Uruchom Workera
          </button>
        </div>
        {report && (
          <p className="ok-box">
            Dzień {formatDate(report.day)}: zapisano płatności: <strong>{report.paymentsRecorded}</strong>, wysłano przypomnień:{' '}
            <strong>{report.remindersSent}</strong>
          </p>
        )}
        {error && <div className="error">{error}</div>}
      </div>
      <div className="card">
        <h2>Skrzynka symulatora e-mail</h2>
        {outbox.length === 0 ? (
          <p className="muted">Brak wysłanych wiadomości.</p>
        ) : (
          <ul className="mails">
            {outbox.map((m, i) => (
              <li key={i}>
                <strong>{m.subject}</strong>
                <span className="muted">
                  do: {m.to} · {new Date(m.sentAt).toLocaleString('pl-PL')}
                </span>
                <p>{m.body}</p>
              </li>
            ))}
          </ul>
        )}
      </div>
    </section>
  )
}
