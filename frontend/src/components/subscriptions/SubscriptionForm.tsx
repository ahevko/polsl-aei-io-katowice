// Formularz dodawania / edycji subskrypcji (UC "Dodaj subskrypcję",
// "Edytuj subskrypcję", include: Przypisz kategorię, Wylicz datę następnej
// płatności). Cała operacja mieści się na jednym ekranie (wymaganie WSS).
import { useMemo, useState } from 'react'
import type { FormEvent } from 'react'
import { ApiError } from '../../api/httpClient'
import { CYCLES } from '../../api/types'
import type { Subscription, SubscriptionInput } from '../../api/types'
import { useDictionaries } from '../../hooks/useDictionaries'
import { useI18n } from '../../i18n/I18nProvider'
import { errorMessage, fieldError } from '../../lib/errors'
import { todayISO } from '../../lib/format'
import { Icon } from '../ui/Icon'
import { MoneyInput } from '../ui/Inputs'
import { Field, Segmented, ServiceAvatar, cssVars } from '../ui/Primitives'
import { SERVICE_TEMPLATES } from './templates'
import type { ServiceTemplate } from './templates'

interface Props {
  initial?: Subscription
  /** Kopia istniejącej subskrypcji ("Duplikuj") - formularz nowej z wypełnionymi polami. */
  copyOf?: Subscription
  baseCurrency: string
  onSubmit: (input: SubscriptionInput) => Promise<void>
  onCancel: () => void
}

export function SubscriptionForm({ initial, copyOf, baseCurrency, onSubmit, onCancel }: Props) {
  const i18n = useI18n()
  const { t } = i18n
  const { categories, currencies, categoryName, categoryColor } = useDictionaries()
  const src = initial ?? copyOf
  const [name, setName] = useState(src ? (copyOf ? `${src.name} (${t('subs.copySuffix')})` : src.name) : '')
  const [amount, setAmount] = useState<number | null>(src ? src.price.amount : null)
  const [currency, setCurrency] = useState(src?.price.currency ?? baseCurrency)
  const [cycle, setCycle] = useState(src?.cycle ?? 'MONTHLY')
  const [nextDate, setNextDate] = useState(initial?.nextPaymentDate ?? todayISO())
  const [categoryIds, setCategoryIds] = useState<string[]>(src?.categoryIds ?? [])
  const [url, setUrl] = useState(src?.url ?? '')
  const [notes, setNotes] = useState(src?.notes ?? '')
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  const [showTemplates, setShowTemplates] = useState(!src)

  // dostępne waluty + dotychczasowa waluta edytowanej subskrypcji (nawet jeśli wyłączona)
  const currencyOptions = useMemo(() => {
    const codes = currencies.map((c) => c.code)
    if (initial && !codes.includes(initial.price.currency)) codes.push(initial.price.currency)
    return codes
  }, [currencies, initial])



  const applyTemplate = (tpl: ServiceTemplate) => {
    setName(tpl.name)
    setCycle(tpl.cycle)
    setUrl(tpl.url)
    if (categories.some((c) => c.id === tpl.category)) setCategoryIds([tpl.category])
    setShowTemplates(false)
    window.setTimeout(() => document.getElementById('sub-amount')?.focus(), 0)
  }

  const toggleCategory = (id: string) => setCategoryIds((ids) => (ids.includes(id) ? ids.filter((x) => x !== id) : [...ids, id]))

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    if (amount === null) {
      setError(new ApiError(400, '', { field: 'amount', reason: 'amount_invalid' }))
      return
    }
    setBusy(true)
    try {
      await onSubmit({ name: name.trim(), amount, currency, cycle, nextPaymentDate: nextDate, categoryIds, notes, url })
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const fe = (f: string) => fieldError(error, f, i18n)
  const known = ['name', 'amount', 'currency', 'cycle', 'nextPaymentDate', 'categoryIds', 'url', 'notes']
  const generic = error && !(error instanceof ApiError && error.field && known.includes(error.field)) ? errorMessage(error, i18n) : null

  return (
    <form className="form sub-form" onSubmit={submit} noValidate>
      {generic && (
        <div className="alert alert-error" role="alert">
          <Icon name="alert" /> <span>{generic}</span>
        </div>
      )}

      {showTemplates && (
        <section className="templates" aria-labelledby="tpl-title">
          <div className="templates-head">
            <h2 id="tpl-title">{t('form.templates.title')}</h2>
            <button type="button" className="link-btn" onClick={() => setShowTemplates(false)}>
              {t('form.templates.skip')}
            </button>
          </div>
          <div className="template-grid">
            {SERVICE_TEMPLATES.map((tpl) => (
              <button key={tpl.name} type="button" className="template" onClick={() => applyTemplate(tpl)}>
                <ServiceAvatar name={tpl.name} size={28} />
                <span>{tpl.name}</span>
              </button>
            ))}
          </div>
        </section>
      )}

      <div className="form-grid">
        <Field label={t('form.name')} error={fe('name')} className="span-2">
          {(id, d) => (
            <div className="name-row">
              <ServiceAvatar name={name || '?'} size={38} />
              <input id={id} value={name} onChange={(e) => setName(e.target.value)} maxLength={100} required aria-describedby={d} aria-invalid={!!fe('name') || undefined} placeholder={t('form.namePlaceholder')} autoFocus={!showTemplates && !initial} />
            </div>
          )}
        </Field>

        <Field label={t('form.amount')} hint={t('form.amountHint')} error={fe('amount')} id="sub-amount">
          {(id, d) => <MoneyInput id={id} value={amount} onChange={setAmount} describedBy={d} invalid={!!fe('amount')} required />}
        </Field>
        <Field label={t('form.currency')} error={fe('currency')}>
          {(id) => (
            <select id={id} value={currency} onChange={(e) => setCurrency(e.target.value)}>
              {currencyOptions.map((c) => (
                <option key={c} value={c}>
                  {c} - {i18n.currencyName(c)}
                </option>
              ))}
            </select>
          )}
        </Field>

        <div className="field span-2">
          <span className="field-label" id="cycle-label">
            {t('form.cycle')}
          </span>
          <Segmented value={cycle} onChange={setCycle} label={t('form.cycle')} options={CYCLES.map((c) => ({ value: c, label: t(`cycle.${c}`) }))} />
        </div>

        <Field
          label={initial ? t('form.dateEdit') : t('form.date')}
          hint={t('form.dateHint')}
          error={fe('nextPaymentDate')}
          className="span-2"
        >
          {(id, d) => <input id={id} type="date" value={nextDate} onChange={(e) => setNextDate(e.target.value)} required aria-describedby={d} aria-invalid={!!fe('nextPaymentDate') || undefined} />}
        </Field>

        <div className="field span-2">
          <span className="field-label">{t('form.categories')}</span>
          <div className="chips" role="group" aria-label={t('form.categories')}>
            {categories.map((c) => (
              <button
                key={c.id}
                type="button"
                className={categoryIds.includes(c.id) ? 'chip selected' : 'chip'}
                aria-pressed={categoryIds.includes(c.id)}
                onClick={() => toggleCategory(c.id)}
                style={cssVars({ '--chip-color': categoryColor(c.id) })}
              >
                <i className="chip-dot" aria-hidden="true" />
                {categoryName(c.id)}
              </button>
            ))}
          </div>
          {fe('categoryIds') ? <p className="field-error">{fe('categoryIds')}</p> : <p className="field-hint">{initial ? t('form.categoriesHintEdit') : t('form.categoriesHint')}</p>}
        </div>

        <Field label={t('form.url')} hint={t('form.urlHint')} error={fe('url')} className="span-2">
          {(id, d) => <input id={id} type="text" inputMode="url" value={url} onChange={(e) => setUrl(e.target.value)} maxLength={300} placeholder="netflix.com" aria-describedby={d} />}
        </Field>
        <Field label={t('form.notes')} error={fe('notes')} className="span-2">
          {(id) => <textarea id={id} value={notes} onChange={(e) => setNotes(e.target.value)} maxLength={500} rows={3} placeholder={t('form.notesPlaceholder')} />}
        </Field>
      </div>

      <div className="form-actions">
        <button type="button" className="btn" onClick={onCancel}>
          {t('common.cancel')}
        </button>
        <button type="submit" className="btn btn-primary" disabled={busy || !name.trim()}>
          {busy ? t('common.wait') : initial ? t('form.saveChanges') : t('form.add')}
        </button>
      </div>
    </form>
  )
}
