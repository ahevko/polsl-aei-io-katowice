// UC: Przeglądaj historię płatności, Edycja płatności (extend), Eksportuj dane do CSV (extend).
import { useCallback, useEffect, useState } from 'react'
import { useAuth } from '../auth/AuthContext'
import { ApiError } from '../api/httpClient'
import { formatDate, formatMoney } from '../types'
import type { Payment } from '../types'

export function HistoryPage() {
  const { api } = useAuth()
  const [items, setItems] = useState<Payment[] | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [editing, setEditing] = useState<{ id: string; amount: string; date: string } | null>(null)

  const reload = useCallback(() => {
    api.analytics
      .payments()
      .then(setItems)
      .catch(() => setError('Nie udało się pobrać historii'))
  }, [api])

  useEffect(reload, [reload])

  async function saveEdit() {
    if (!editing) return
    setError(null)
    try {
      await api.analytics.updatePayment(editing.id, Number(editing.amount.replace(',', '.')), editing.date)
      setEditing(null)
      reload()
    } catch (e) {
      setError(e instanceof ApiError ? e.message : 'Nie udało się zapisać zmian')
    }
  }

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
          Historia jest pusta. Wpisy dodaje automatycznie Worker w dniu płatności – możesz go uruchomić ręcznie w zakładce „Powiadomienia”.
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
                <th />
              </tr>
            </thead>
            <tbody>
              {items.map((p) =>
                editing?.id === p.id ? (
                  <tr key={p.id}>
                    <td data-label="Data">
                      <input type="date" value={editing.date} onChange={(e) => setEditing({ ...editing, date: e.target.value })} />
                    </td>
                    <td data-label="Subskrypcja">{p.subscriptionName}</td>
                    <td data-label="Kwota" className="num">
                      <input inputMode="decimal" value={editing.amount} onChange={(e) => setEditing({ ...editing, amount: e.target.value })} />{' '}
                      {p.amount.currency}
                    </td>
                    <td />
                    <td className="row-actions">
                      <button className="primary" onClick={saveEdit}>
                        Zapisz
                      </button>
                      <button onClick={() => setEditing(null)}>Anuluj</button>
                    </td>
                  </tr>
                ) : (
                  <tr key={p.id}>
                    <td data-label="Data">{formatDate(p.date)}</td>
                    <td data-label="Subskrypcja">{p.subscriptionName}</td>
                    <td data-label="Kwota" className="num">
                      {formatMoney(p.amount)}
                    </td>
                    <td data-label="W walucie bazowej" className="num">
                      {formatMoney(p.converted)}
                    </td>
                    <td className="row-actions">
                      <button onClick={() => setEditing({ id: p.id, amount: String(p.amount.amount), date: p.date })}>Edytuj</button>
                    </td>
                  </tr>
                ),
              )}
            </tbody>
          </table>
        </div>
      )}
    </section>
  )
}
