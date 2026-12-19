// UC "Zarządzaj słownikiem walut" (extend: "Aktualizuj kursy walut"):
// kursy względem PLN, dostępność walut i pobieranie kursów z API NBP.
import { useState } from 'react'
import type { FormEvent } from 'react'
import type { CurrencyRate } from '../../api/types'
import { useAuth } from '../../auth/AuthContext'
import { useFeedback } from '../../components/ui/Feedback'
import { Icon } from '../../components/ui/Icon'
import { ErrorBox, Field, PageHeader, Spinner } from '../../components/ui/Primitives'
import { invalidateDictionaries } from '../../hooks/useDictionaries'
import { useDocumentTitle, useResource } from '../../hooks/useResource'
import { useI18n } from '../../i18n/I18nProvider'
import { errorMessage } from '../../lib/errors'
import { parseAmount } from '../../lib/format'

export function AdminCurrenciesPage() {
  const i18n = useI18n()
  const { t, dateTime, currencyName, locale } = i18n
  const { api } = useAuth()
  const { toast } = useFeedback()
  useDocumentTitle(t('nav.admin.currencies'))
  const list = useResource(() => api.admin.currencies(), [api])
  const [drafts, setDrafts] = useState<Record<string, string>>({})
  const [code, setCode] = useState('')
  const [rate, setRate] = useState('')
  const [refreshing, setRefreshing] = useState(false)

  const fmtRate = (n: number) => new Intl.NumberFormat(locale, { minimumFractionDigits: 4, maximumFractionDigits: 6 }).format(n)
  const changed = () => {
    invalidateDictionaries()
    return list.reload()
  }

  const update = async (c: CurrencyRate, change: { rate?: number; active?: boolean }) => {
    try {
      await api.admin.updateCurrency(c.code, change)
      setDrafts((d) => {
        const next = { ...d }
        delete next[c.code]
        return next
      })
      await changed()
      toast(t('admin.currencies.saved', { code: c.code }))
    } catch (err) {
      toast(errorMessage(err, i18n), 'error')
    }
  }

  const add = async (e: FormEvent) => {
    e.preventDefault()
    const r = parseAmount(rate)
    if (r === null) {
      toast(t('errors.reasons.rate_range'), 'error')
      return
    }
    try {
      await api.admin.createCurrency(code, r)
      setCode('')
      setRate('')
      await changed()
      toast(t('admin.currencies.added', { code: code.toUpperCase() }))
    } catch (err) {
      toast(errorMessage(err, i18n), 'error')
    }
  }

  const refresh = async () => {
    setRefreshing(true)
    try {
      const res = await api.admin.refreshRates()
      await changed()
      toast(t('admin.currencies.refreshed', { count: res.updated.length, source: res.source }))
      if (res.missing?.length) toast(t('admin.currencies.missing', { codes: res.missing.join(', ') }), 'info')
    } catch (err) {
      toast(errorMessage(err, i18n), 'error')
    } finally {
      setRefreshing(false)
    }
  }

  return (
    <>
      <PageHeader
        title={t('nav.admin.currencies')}
        lead={t('admin.currencies.lead')}
        actions={
          list.data?.apiSource ? (
            <button type="button" className="btn btn-primary" onClick={refresh} disabled={refreshing}>
              <Icon name="refresh" /> {refreshing ? t('common.wait') : t('admin.currencies.refresh', { source: list.data.apiSource })}
            </button>
          ) : undefined
        }
      />
      {list.error ? (
        <ErrorBox message={errorMessage(list.error, i18n)} onRetry={list.reload} />
      ) : !list.data ? (
        <Spinner />
      ) : (
        <>
          <div className="table-wrap">
            <table className="table">
              <thead>
                <tr>
                  <th scope="col">{t('admin.currencies.code')}</th>
                  <th scope="col">{t('admin.currencies.rate')}</th>
                  <th scope="col">{t('admin.currencies.source')}</th>
                  <th scope="col">{t('admin.currencies.updated')}</th>
                  <th scope="col">{t('admin.currencies.available')}</th>
                </tr>
              </thead>
              <tbody>
                {list.data.items.map((c) => {
                  const base = c.code === 'PLN'
                  const draft = drafts[c.code]
                  return (
                    <tr key={c.code} className={c.active ? '' : 'is-paused'}>
                      <td>
                        <strong>{c.code}</strong> <span className="muted small">{currencyName(c.code)}</span>
                      </td>
                      <td>
                        {base ? (
                          <span className="muted">{t('admin.currencies.base')}</span>
                        ) : (
                          <form
                            className="inline-edit"
                            onSubmit={(e) => {
                              e.preventDefault()
                              const n = parseAmount(draft ?? '')
                              if (n !== null) void update(c, { rate: n })
                            }}
                          >
                            <input
                              inputMode="decimal"
                              value={draft ?? fmtRate(c.rate)}
                              onChange={(e) => setDrafts({ ...drafts, [c.code]: e.target.value })}
                              aria-label={t('admin.currencies.rateFor', { code: c.code })}
                            />
                            <span className="muted small">PLN</span>
                            {draft !== undefined && (
                              <button type="submit" className="btn btn-small btn-primary">
                                {t('common.save')}
                              </button>
                            )}
                          </form>
                        )}
                      </td>
                      <td>
                        <span className={`badge rate-${c.source.toLowerCase()}`}>{i18n.tryT(`admin.currencies.sources.${c.source}`) ?? c.source}</span>
                      </td>
                      <td>{dateTime(c.updatedAt)}</td>
                      <td>
                        <label className="switch">
                          <input type="checkbox" role="switch" checked={c.active} disabled={base} onChange={(e) => void update(c, { active: e.target.checked })} />
                          <span className="sr-only">{t('admin.currencies.available')}</span>
                        </label>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
          <form className="panel form inline-add" onSubmit={add}>
            <h2>{t('admin.currencies.add')}</h2>
            <div className="form-grid">
              <Field label={t('admin.currencies.code')} hint={t('admin.currencies.codeHint')}>
                {(id, d) => <input id={id} value={code} onChange={(e) => setCode(e.target.value.toUpperCase().slice(0, 3))} pattern="[A-Za-z]{3}" required aria-describedby={d} placeholder="GBP" />}
              </Field>
              <Field label={t('admin.currencies.rate')} hint={t('admin.currencies.rateHint')}>
                {(id, d) => <input id={id} value={rate} onChange={(e) => setRate(e.target.value)} inputMode="decimal" required aria-describedby={d} placeholder="4,95" />}
              </Field>
            </div>
            <div className="form-actions start">
              <button type="submit" className="btn btn-primary" disabled={code.length !== 3 || !rate}>
                <Icon name="plus" /> {t('admin.currencies.addButton')}
              </button>
            </div>
          </form>
          <p className="muted small">{t('admin.currencies.note')}</p>
        </>
      )}
    </>
  )
}
