// UC "Zarządzaj katalogiem usług" (extend: "Porównaj z cenami
// referencyjnymi"). Katalog popularnych platform podpowiada użytkownikom
// plany i ceny w formularzu subskrypcji. Ceny referencyjne pochodzą
// z zewnętrznego serwisu cen (pobiera je serwer) - administrator decyduje,
// które przyjąć; ostatnie słowo zawsze należy do niego.
import { Fragment, useMemo, useState } from 'react'
import type { FormEvent } from 'react'
import { ApiError } from '../../api/httpClient'
import type { CatalogPayload } from '../../api/services'
import { CYCLES } from '../../api/types'
import type { BillingCycle, CatalogEntry, Category, PriceComparison, ReferenceView } from '../../api/types'
import { useAuth } from '../../auth/AuthContext'
import { Modal, useFeedback } from '../../components/ui/Feedback'
import { Icon } from '../../components/ui/Icon'
import { ErrorBox, Field, PageHeader, ServiceAvatar, Spinner } from '../../components/ui/Primitives'
import { useDocumentTitle, useResource } from '../../hooks/useResource'
import { useI18n } from '../../i18n/I18nProvider'
import { errorMessage, fieldError } from '../../lib/errors'
import { parseAmount } from '../../lib/format'

const CURRENCIES = ['PLN', 'EUR', 'USD']

export function AdminCatalogPage() {
  const i18n = useI18n()
  const { t, money, dateTime } = i18n
  const { api } = useAuth()
  const { toast, confirm } = useFeedback()
  useDocumentTitle(t('nav.admin.catalog'))
  // administrator nie ma własnych kategorii - słownik systemowy z panelu administracyjnego
  const cats = useResource(() => api.admin.categories(), [api])
  const categoryName = (id: string) => cats.data?.find((c) => c.id === id)?.name ?? id
  const list = useResource(() => api.admin.catalog(), [api])
  const [ref, setRef] = useState<ReferenceView | null>(null)
  const [refError, setRefError] = useState<unknown>(null)
  const [loadingRef, setLoadingRef] = useState(false)
  const [editing, setEditing] = useState<CatalogEntry | 'new' | null>(null)
  const [onlyDiff, setOnlyDiff] = useState(false)

  const loadReference = async (refresh: boolean) => {
    setLoadingRef(true)
    setRefError(null)
    try {
      setRef(await api.admin.catalogReference(refresh))
    } catch (err) {
      setRefError(err)
    } finally {
      setLoadingRef(false)
    }
  }

  const cmp = useMemo(() => {
    const m = new Map<string, PriceComparison>()
    for (const p of ref?.prices ?? []) m.set(`${p.entryId}/${p.planId}/${p.currency}`, p)
    return m
  }, [ref])
  const differs = (p?: PriceComparison) => !!p?.reference && p.catalog !== p.reference.amount

  const accept = async (entry: CatalogEntry, planId: string, currency: string) => {
    try {
      const updated = await api.admin.acceptReference(entry.id, planId, currency)
      list.setData((prev) => (prev ?? []).map((x) => (x.id === updated.id ? updated : x)))
      await loadReference(false)
      toast(t('admin.catalog.accepted'))
    } catch (err) {
      toast(errorMessage(err, i18n), 'error')
    }
  }

  const importService = async (id: string) => {
    try {
      const created = await api.admin.importReference(id)
      list.setData((prev) => [...(prev ?? []), created])
      await loadReference(false)
      toast(t('admin.catalog.imported', { name: created.name }))
    } catch (err) {
      toast(errorMessage(err, i18n), 'error')
    }
  }

  const remove = async (e: CatalogEntry) => {
    const ok = await confirm({ title: t('admin.catalog.deleteTitle', { name: e.name }), body: t('admin.catalog.deleteText'), confirmLabel: t('admin.catalog.delete'), danger: true })
    if (!ok) return
    try {
      await api.admin.deleteCatalog(e.id)
      list.setData((prev) => (prev ?? []).filter((x) => x.id !== e.id))
      toast(t('admin.catalog.deleted'))
    } catch (err) {
      toast(errorMessage(err, i18n), 'error')
    }
  }

  const entries = (list.data ?? []).filter((e) => !onlyDiff || e.plans.some((p) => CURRENCIES.some((c) => differs(cmp.get(`${e.id}/${p.id}/${c}`)))))
  const diffCount = (ref?.prices ?? []).filter(differs).length

  return (
    <>
      <PageHeader
        title={t('nav.admin.catalog')}
        lead={t('admin.catalog.lead')}
        actions={
          <>
            <button type="button" className="btn" onClick={() => loadReference(!!ref)} disabled={loadingRef}>
              <Icon name="refresh" /> {ref ? t('admin.catalog.refreshReference') : t('admin.catalog.loadReference')}
            </button>
            <button type="button" className="btn btn-primary" onClick={() => setEditing('new')}>
              <Icon name="plus" /> {t('admin.catalog.add')}
            </button>
          </>
        }
      />

      <div className="panel reference-bar">
        <Icon name="database" />
        <div>
          {loadingRef ? (
            <span>{t('common.loading')}</span>
          ) : refError ? (
            <span className="text-danger">{errorMessage(refError, i18n)}</span>
          ) : ref ? (
            <span>
              {t('admin.catalog.referenceFrom', { date: dateTime(ref.fetchedAt) })} {diffCount > 0 ? t('admin.catalog.differences', { count: diffCount }) : t('admin.catalog.noDifferences')}
            </span>
          ) : (
            <span className="muted">{t('admin.catalog.referenceHint')}</span>
          )}
        </div>
        {ref && diffCount > 0 && (
          <label className="check check-small">
            <input type="checkbox" checked={onlyDiff} onChange={(e) => setOnlyDiff(e.target.checked)} />
            <span>{t('admin.catalog.onlyDiff')}</span>
          </label>
        )}
      </div>

      {ref && ref.newServices.length > 0 && (
        <section className="panel">
          <div className="panel-head">
            <h2>{t('admin.catalog.newServices')}</h2>
          </div>
          <p className="muted small">{t('admin.catalog.newServicesHint')}</p>
          <ul className="dict-list">
            {ref.newServices.map((s) => (
              <li key={s.id}>
                <ServiceAvatar name={s.name} size={26} />
                <span className="dict-name">{s.name}</span>
                <span className="muted small">{t('admin.catalog.plans', { count: s.plans })}</span>
                <button type="button" className="btn btn-small" onClick={() => importService(s.id)}>
                  <Icon name="download" size={15} /> {t('admin.catalog.import')}
                </button>
              </li>
            ))}
          </ul>
        </section>
      )}

      {list.error ? (
        <ErrorBox message={errorMessage(list.error, i18n)} onRetry={list.reload} />
      ) : !list.data ? (
        <Spinner />
      ) : (
        <div className="table-wrap">
          <table className="table catalog-table">
            <caption className="sr-only">{t('nav.admin.catalog')}</caption>
            <thead>
              <tr>
                <th scope="col">{t('admin.catalog.plan')}</th>
                <th scope="col">{t('form.cycle')}</th>
                {CURRENCIES.map((c) => (
                  <th key={c} scope="col" className="num">
                    {c}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {entries.map((e) => (
                <Fragment key={e.id}>
                  <tr className="catalog-entry">
                    <th scope="rowgroup" colSpan={2 + CURRENCIES.length}>
                      <div className="catalog-entry-head">
                        <ServiceAvatar name={e.name} size={28} muted={!e.active} />
                        <strong>{e.name}</strong>
                        <span className="muted small">{categoryName(e.categoryId)}</span>
                        {!e.active && <span className="badge badge-muted">{t('admin.catalog.inactive')}</span>}
                        <span className="catalog-entry-actions">
                          <button type="button" className="icon-btn" aria-label={t('admin.catalog.editNamed', { name: e.name })} onClick={() => setEditing(e)}>
                            <Icon name="edit" size={16} />
                          </button>
                          <button type="button" className="icon-btn danger" aria-label={t('admin.catalog.deleteNamed', { name: e.name })} onClick={() => remove(e)}>
                            <Icon name="trash" size={16} />
                          </button>
                        </span>
                      </div>
                    </th>
                  </tr>
                  {e.plans.map((p) => (
                    <tr key={p.id}>
                      <td>
                        {p.name}
                        {p.externalRef && <span className="muted small"> · {p.externalRef}</span>}
                      </td>
                      <td>{t(`cycle.${p.cycle}`)}</td>
                      {CURRENCIES.map((c) => {
                        const own = p.prices.find((x) => x.currency === c)
                        const r = cmp.get(`${e.id}/${p.id}/${c}`)
                        const diff = differs(r)
                        return (
                          <td key={c} className={diff ? 'num price-cell has-diff' : 'num price-cell'}>
                            <span>{own ? money(own.amount, c) : <span className="muted">-</span>}</span>
                            {r?.reference && (
                              <span className="ref-price" title={t('admin.catalog.refTitle', { date: dateTime(r.reference.verifiedAt), source: r.reference.origin })}>
                                {diff ? (
                                  <>
                                    {t('admin.catalog.ref')}: {money(r.reference.amount, c)}{' '}
                                    <button type="button" className="link-btn" onClick={() => accept(e, p.id, c)}>
                                      {t('admin.catalog.accept')}
                                    </button>
                                  </>
                                ) : (
                                  <>
                                    <Icon name="check" size={13} /> {t('admin.catalog.matches')}
                                  </>
                                )}
                              </span>
                            )}
                          </td>
                        )
                      })}
                    </tr>
                  ))}
                </Fragment>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {editing && (
        <CatalogDialog
          entry={editing === 'new' ? null : editing}
          categories={cats.data ?? []}
          onClose={() => setEditing(null)}
          onSaved={(saved) => {
            setEditing(null)
            list.setData((prev) => {
              const items = prev ?? []
              return items.some((x) => x.id === saved.id) ? items.map((x) => (x.id === saved.id ? saved : x)) : [...items, saved]
            })
            toast(t('admin.catalog.saved', { name: saved.name }))
          }}
        />
      )}
    </>
  )
}

interface PlanDraft {
  key: string
  id: string
  name: string
  cycle: BillingCycle
  externalRef: string
  prices: Record<string, string>
}

let seq = 0

function CatalogDialog({ entry, categories, onClose, onSaved }: { entry: CatalogEntry | null; categories: Category[]; onClose: () => void; onSaved: (e: CatalogEntry) => void }) {
  const i18n = useI18n()
  const { t, locale } = i18n
  const { api } = useAuth()
  const fmt = (n: number) => new Intl.NumberFormat(locale, { minimumFractionDigits: 2, maximumFractionDigits: 2, useGrouping: false }).format(n)
  const [name, setName] = useState(entry?.name ?? '')
  const [website, setWebsite] = useState(entry?.website ?? '')
  const [categoryId, setCategoryId] = useState(entry?.categoryId ?? 'other')
  const [active, setActive] = useState(entry?.active ?? true)
  const [plans, setPlans] = useState<PlanDraft[]>(
    entry?.plans.map((p) => ({
      key: `p${++seq}`,
      id: p.id,
      name: p.name,
      cycle: p.cycle,
      externalRef: p.externalRef,
      prices: Object.fromEntries(p.prices.map((x) => [x.currency, fmt(x.amount)])),
    })) ?? [{ key: `p${++seq}`, id: '', name: '', cycle: 'MONTHLY', externalRef: '', prices: {} }],
  )
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  const setPlan = (key: string, patch: Partial<PlanDraft>) => setPlans((ps) => ps.map((p) => (p.key === key ? { ...p, ...patch } : p)))

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    const payload: CatalogPayload = {
      name: name.trim(),
      website: website.trim(),
      categoryId,
      color: entry?.color ?? '',
      active,
      plans: [],
    }
    for (const [i, p] of plans.entries()) {
      const prices: Record<string, number> = {}
      for (const c of CURRENCIES) {
        const raw = p.prices[c] ?? ''
        if (raw.trim() === '') continue
        const v = parseAmount(raw)
        if (v === null || v < 0) {
          setError(new ApiError(400, '', { field: `plans.${i}.prices`, reason: 'amount_invalid' }))
          return
        }
        prices[c] = v
      }
      payload.plans.push({ id: p.id, name: p.name.trim(), cycle: p.cycle, externalRef: p.externalRef.trim(), prices })
    }
    setBusy(true)
    try {
      onSaved(await api.admin.saveCatalog(entry?.id ?? null, payload))
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const fe = (f: string) => fieldError(error, f, i18n)
  const planError = (i: number) => fe(`plans.${i}.name`) ?? fe(`plans.${i}.cycle`) ?? fe(`plans.${i}.prices`)
  const known = error instanceof ApiError && error.field && (['name', 'website'].includes(error.field) || /^plans\.\d+\./.test(error.field))

  return (
    <Modal title={entry ? t('admin.catalog.editTitle', { name: entry.name }) : t('admin.catalog.add')} onClose={onClose} size="large">
      <form className="form" onSubmit={submit} noValidate>
        <div className="form-grid">
          <Field label={t('admin.catalog.name')} error={fe('name')}>
            {(id) => <input id={id} value={name} onChange={(e) => setName(e.target.value)} maxLength={100} required autoFocus />}
          </Field>
          <Field label={t('form.url')} error={fe('website')}>
            {(id) => <input id={id} value={website} onChange={(e) => setWebsite(e.target.value)} maxLength={300} placeholder="netflix.com" />}
          </Field>
          <Field label={t('admin.catalog.category')} hint={t('admin.catalog.categoryHint')}>
            {(id, d) => (
              <select id={id} value={categoryId} onChange={(e) => setCategoryId(e.target.value)} aria-describedby={d}>
                {categories.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.name}
                  </option>
                ))}
              </select>
            )}
          </Field>
          <label className="check field-check">
            <input type="checkbox" checked={active} onChange={(e) => setActive(e.target.checked)} />
            <span>{t('admin.catalog.activeLabel')}</span>
          </label>
        </div>

        <fieldset className="fieldset">
          <legend>{t('admin.catalog.plansTitle')}</legend>
          <div className="plan-editor">
            {plans.map((p, i) => (
              <div key={p.key} className="plan-edit-row">
                <input value={p.name} onChange={(e) => setPlan(p.key, { name: e.target.value })} maxLength={30} placeholder={t('admin.catalog.planName')} aria-label={t('admin.catalog.planName')} />
                <select value={p.cycle} onChange={(e) => setPlan(p.key, { cycle: e.target.value as BillingCycle })} aria-label={t('form.cycle')}>
                  {CYCLES.map((c) => (
                    <option key={c} value={c}>
                      {t(`cycle.${c}`)}
                    </option>
                  ))}
                </select>
                {CURRENCIES.map((c) => (
                  <span key={c} className="price-input">
                    <input inputMode="decimal" value={p.prices[c] ?? ''} onChange={(e) => setPlan(p.key, { prices: { ...p.prices, [c]: e.target.value } })} aria-label={`${p.name || t('admin.catalog.planName')} - ${c}`} />
                    <span aria-hidden="true">{c}</span>
                  </span>
                ))}
                <input value={p.externalRef} onChange={(e) => setPlan(p.key, { externalRef: e.target.value })} placeholder={t('admin.catalog.externalRef')} aria-label={t('admin.catalog.externalRef')} className="ref-input" />
                <button type="button" className="icon-btn" onClick={() => setPlans((ps) => ps.filter((x) => x.key !== p.key))} disabled={plans.length === 1} aria-label={t('admin.catalog.removePlan')}>
                  <Icon name="x" size={16} />
                </button>
                {planError(i) && <p className="field-error plan-error">{planError(i)}</p>}
              </div>
            ))}
          </div>
          <button type="button" className="btn btn-small" onClick={() => setPlans((ps) => [...ps, { key: `p${++seq}`, id: '', name: '', cycle: 'MONTHLY', externalRef: '', prices: {} }])} disabled={plans.length >= 12}>
            <Icon name="plus" size={16} /> {t('admin.catalog.addPlan')}
          </button>
          <p className="field-hint">{t('admin.catalog.pricesHint')}</p>
        </fieldset>

        {error !== null && !known && <p className="field-error">{errorMessage(error, i18n)}</p>}
        <div className="modal-actions">
          <button type="button" className="btn" onClick={onClose}>
            {t('common.cancel')}
          </button>
          <button type="submit" className="btn btn-primary" disabled={busy || !name.trim()}>
            {t('common.save')}
          </button>
        </div>
      </form>
    </Modal>
  )
}
