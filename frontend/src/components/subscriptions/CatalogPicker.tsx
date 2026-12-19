// Wybór usługi z katalogu (popularne platformy z planami i cenami).
// Katalog prowadzi administrator; formularz wypełnia się danymi planu,
// a użytkownik może je jeszcze zmienić.
import { useMemo, useState } from 'react'
import type { CatalogEntry, CatalogPlan } from '../../api/types'
import { useI18n } from '../../i18n/I18nProvider'
import { Icon } from '../ui/Icon'
import { ServiceAvatar } from '../ui/Primitives'

export function catalogPrice(plan: CatalogPlan, currency: string) {
  return plan.prices.find((p) => p.currency === currency) ?? plan.prices[0]
}

export function CatalogPicker(props: {
  entries: CatalogEntry[]
  currency: string
  onPick: (entry: CatalogEntry, plan: CatalogPlan | null) => void
  onSkip: () => void
}) {
  const { t, money } = useI18n()
  const [q, setQ] = useState('')
  const [open, setOpen] = useState<CatalogEntry | null>(null)
  const list = useMemo(() => {
    const s = q.trim().toLowerCase()
    return s ? props.entries.filter((e) => e.name.toLowerCase().includes(s)) : props.entries
  }, [q, props.entries])

  return (
    <section className="templates" aria-labelledby="tpl-title">
      <div className="templates-head">
        <h2 id="tpl-title">{open ? open.name : t('form.templates.title')}</h2>
        {open ? (
          <button type="button" className="link-btn" onClick={() => setOpen(null)}>
            <Icon name="arrowLeft" size={14} /> {t('form.templates.back')}
          </button>
        ) : (
          <button type="button" className="link-btn" onClick={props.onSkip}>
            {t('form.templates.skip')}
          </button>
        )}
      </div>
      {open ? (
        <>
          <p className="field-hint">{t('form.templates.pickPlan')}</p>
          <div className="plan-grid">
            {open.plans.map((p) => {
              const price = catalogPrice(p, props.currency)
              return (
                <button key={p.id} type="button" className="plan-option" onClick={() => props.onPick(open, p)}>
                  <strong>{p.name}</strong>
                  <span>{price ? money(price.amount, price.currency) : '-'}</span>
                  <span className="muted small">{t(`cycle.${p.cycle}`)}</span>
                </button>
              )
            })}
            <button type="button" className="plan-option plan-other" onClick={() => props.onPick(open, null)}>
              <strong>{t('form.templates.otherPlan')}</strong>
              <span className="muted small">{t('form.templates.otherPlanHint')}</span>
            </button>
          </div>
        </>
      ) : (
        <>
          {props.entries.length > 8 && (
            <label className="search search-small">
              <Icon name="search" size={15} />
              <span className="sr-only">{t('form.templates.search')}</span>
              <input type="search" value={q} onChange={(e) => setQ(e.target.value)} placeholder={t('form.templates.search')} />
            </label>
          )}
          <div className="template-grid">
            {list.map((e) => (
              <button key={e.id} type="button" className="template" title={e.name} onClick={() => (e.plans.length > 0 ? setOpen(e) : props.onPick(e, null))}>
                <ServiceAvatar name={e.name} size={28} />
                <span>{e.name}</span>
              </button>
            ))}
            {list.length === 0 && <p className="muted small">{t('form.templates.none')}</p>}
          </div>
        </>
      )}
    </section>
  )
}
