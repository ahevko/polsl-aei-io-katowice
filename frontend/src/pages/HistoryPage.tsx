// UC: Przeglądaj historię płatności, Eksportuj dane do CSV.
import { useEffect, useState } from 'react'
import { useAuth } from '../auth/AuthContext'
import { formatDate, formatMoney } from '../types'
import type { Payment } from '../types'

export function HistoryPage() {
  const { api } = useAuth()
  const [items, setItems] = useState<Payment[] | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    api.analytics
      .payments()
      .then(setItems)
      .catch(() => setError('Nie udało się pobrać historii'))
  }, [api])

  return (
    <section>
      <header className="page-header">
        <h1>Historia płatności</h1>
        <button onClick={() => api.analytics.exportCsv().catch(() => setError('Eksport nie powiódł się'))} disabled={!items?.length}>
          Eksportuj do CSV
        </button>
      </header>
      {error && <div className="error">{error}</div>}
      {items && items.length === 0 && (
        <div className="card empty">
          Historia jest pusta. Wpisy dodaje automatycznie Worker w dniu płatności (na razie można go odpalić przez POST /api/dev/worker/run).
        </div>
      )}
      {items && items.length > 0 && (
        <div className="card table-wrap">
          <table>
            <thead>
              <tr>
                <th>Data</th>
                <th>Subskrypcja</th>
                <th className="num">Kwota</th>
                <th className="num">W walucie bazowej</th>
              </tr>
            </thead>
            <tbody>
              {items.map((p) => (
                <tr key={p.id}>
                  <td data-label="Data">{formatDate(p.date)}</td>
                  <td data-label="Subskrypcja">{p.subscriptionName}</td>
                  <td data-label="Kwota" className="num">
                    {formatMoney(p.amount)}
                  </td>
                  <td data-label="W walucie bazowej" className="num">
                    {formatMoney(p.converted)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  )
}
