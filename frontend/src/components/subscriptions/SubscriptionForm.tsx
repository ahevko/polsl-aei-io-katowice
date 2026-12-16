// Formularz dodawania / edycji subskrypcji (UC "Dodaj subskrypcję",
// "Edytuj subskrypcję", include: Przypisz kategorię, Wylicz datę następnej
// płatności; extend: Udostępnij subskrypcję).
// Cała operacja mieści się na jednym ekranie (wymaganie WSS).
import { useEffect, useMemo, useState } from 'react'
import type { FormEvent } from 'react'
import { ApiError } from '../../api/httpClient'
import { CYCLES } from '../../api/types'
import type { PaymentPreview, PlanType, Subscription, SubscriptionInput } from '../../api/types'
import { useAuth } from '../../auth/AuthContext'
import { useDebounced } from '../../hooks/useResource'
import { useDictionaries } from '../../hooks/useDictionaries'
import { useI18n } from '../../i18n/I18nProvider'
import { errorMessage, fieldError } from '../../lib/errors'
import { todayISO } from '../../lib/format'
import { Icon } from '../ui/Icon'
import { MoneyInput } from '../ui/Inputs'
import { Field, Segmented, ServiceAvatar, cssVars } from '../ui/Primitives'
import { SERVICE_TEMPLATES } from './templates'
import type { ServiceTemplate } from './templates'
import { SharingEditor, initialSharing, parsePercent } from './Sharing'
import type { SharingState } from './Sharing'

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
  const { t, money, date } = i18n
  const { api } = useAuth()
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
  const [record, setRecord] = useState(true)
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  const [preview, setPreview] = useState<PaymentPreview | null>(null)
  const [showTemplates, setShowTemplates] = useState(!src)
  const [typeName, setTypeName] = useState(src?.typeName ?? '')
  const [types, setTypes] = useState<PlanType[]>([])
  // podział kosztów edytuje tylko właściciel (kopia zaczyna bez uczestników)
  const isOwner = !initial || initial.role === 'OWNER'
  const [sharing, setSharing] = useState<SharingState>(() => initialSharing(copyOf ? undefined : initial, i18n.lang))

  useEffect(() => {
    let alive = true
    api.personal.types().then((x) => alive && setTypes(x)).catch(() => undefined)
    return () => {
      alive = false
    }
  }, [api, src])

  // dostępne waluty + dotychczasowa waluta edytowanej subskrypcji (nawet jeśli wyłączona)
  const currencyOptions = useMemo(() => {
    const codes = currencies.map((c) => c.code)
    if (initial && !codes.includes(initial.price.currency)) codes.push(initial.price.currency)
    return codes
  }, [currencies, initial])

  const isPast = nextDate !== '' && nextDate < todayISO()
  const previewKey = useDebounced(`${nextDate}|${cycle}|${amount}|${currency}`, 350)

  // podgląd płatności z przeszłości (liczy backend - ta sama logika co przy zapisie)
  useEffect(() => {
    if (!isPast || amount === null || amount <= 0) {
      setPreview(null)
      return
    }
    let alive = true
    api.subscriptions
      .preview({ name: name || 'x', amount, currency, cycle, nextPaymentDate: nextDate, categoryIds, notes: '', url: '', recordPastPayments: true, typeName: '' })
      .then((p) => alive && setPreview(p))
      .catch(() => alive && setPreview(null))
    return () => {
      alive = false
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [previewKey, isPast])

  const applyTemplate = (tpl: ServiceTemplate) => {
    setName(tpl.name)
    setCycle(tpl.cycle)
    setUrl(tpl.url)
    if (categories.some((c) => c.id === tpl.category)) setCategoryIds([tpl.category])
    setShowTemplates(false)
    window.setTimeout(() => document.getElementById('sub-amount')?.focus(), 0)
  }

  const sharingInput = () => {
    if (!isOwner) return undefined
    if (!sharing.enabled) return initial?.shared ? { ownerShare: 100, members: [] } : undefined
    return {
      ownerShare: parsePercent(sharing.ownerShare) ?? 0,
      members: sharing.members.map((m) => ({ email: m.email.trim(), share: parsePercent(m.share) ?? 0, canEdit: m.canEdit, reinvite: m.reinvite || undefined })),
    }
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
      await onSubmit({
        name: name.trim(),
        amount,
        currency,
        cycle,
        nextPaymentDate: nextDate,
        categoryIds,
        notes,
        url,
        recordPastPayments: isPast && record,
        typeName: typeName.trim(),
        sharing: sharingInput(),
      })
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const fe = (f: string) => fieldError(error, f, i18n)
  const known = ['name', 'amount', 'currency', 'cycle', 'nextPaymentDate', 'categoryIds', 'url', 'notes', 'typeName', 'ownerShare', 'members']
  const isKnown = (f: string) => known.includes(f) || f.startsWith('members.')
  const generic = error && !(error instanceof ApiError && error.field && isKnown(error.field)) ? errorMessage(error, i18n) : null
  const shareAmount = (percent: number) => (amount !== null ? money((amount * percent) / 100, currency) : '-')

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

        <Field label={t('form.type')} hint={t('form.typeHint')} error={fe('typeName')} id="sub-type" className="span-2">
          {(id, d) => (
            <>
              <input id={id} list="plan-types" value={typeName} onChange={(e) => setTypeName(e.target.value)} maxLength={30} placeholder={t('form.typePlaceholder')} aria-describedby={d} />
              <datalist id="plan-types">
                {types.map((x) => (
                  <option key={x.id} value={x.name} />
                ))}
              </datalist>
            </>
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
          id="sub-date"
        >
          {(id, d) => <input id={id} type="date" value={nextDate} onChange={(e) => setNextDate(e.target.value)} required aria-describedby={d} aria-invalid={!!fe('nextPaymentDate') || undefined} />}
        </Field>

        {isPast && (initial?.status ?? 'ACTIVE') === 'ACTIVE' && (
          <div className="backfill span-2">
            <label className="check">
              <input type="checkbox" checked={record} onChange={(e) => setRecord(e.target.checked)} />
              <span>{t('form.backfill.label')}</span>
            </label>
            {preview && preview.pastPayments > 0 && (
              <p className="backfill-preview" aria-live="polite">
                {record
                  ? t('form.backfill.preview', {
                      count: preview.pastPayments,
                      from: date(preview.firstDate ?? nextDate),
                      to: date(preview.lastDate ?? nextDate),
                      total: money(preview.total.amount, preview.total.currency),
                    })
                  : t('form.backfill.skipped', { count: preview.pastPayments })}{' '}
                {t('form.backfill.next', { date: date(preview.nextPaymentDate) })}
              </p>
            )}
          </div>
        )}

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
          {fe('categoryIds') ? (
            <p className="field-error">{fe('categoryIds')}</p>
          ) : (
            <p className="field-hint">
              {initial ? t('form.categoriesHintEdit') : t('form.categoriesHint')} {initial?.shared && t('form.categoriesShared')}
            </p>
          )}
        </div>

        {isOwner ? (
          <SharingEditor value={sharing} onChange={setSharing} amountText={shareAmount} error={error} i18n={i18n} />
        ) : (
          <p className="field-hint span-2">
            <Icon name="users" size={15} /> {t('sharing.memberEditing', { owner: initial?.ownerEmail ?? '' })}
          </p>
        )}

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
