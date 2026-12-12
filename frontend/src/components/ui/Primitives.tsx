// Drobne elementy interfejsu używane w wielu widokach.
import { useId } from 'react'
import type { CSSProperties, ReactNode } from 'react'
import type { Money as MoneyValue, SubscriptionStatus } from '../../api/types'
import { useI18n } from '../../i18n/I18nProvider'
import { hashIndex, initials } from '../../lib/format'
import { Icon } from './Icon'
import type { IconName } from './Icon'

/** Zmienne CSS w atrybucie style (React nie zna nazw "--x"). */
export function cssVars(vars: Record<string, string | number>): CSSProperties {
  return vars as CSSProperties
}

/** Znak firmowy: pierścień "cyklu" z dwoma odcinkami i punktem płatności. */
export function Logo({ size = 28, withText = true }: { size?: number; withText?: boolean }) {
  return (
    <span className="logo">
      <svg width={size} height={size} viewBox="0 0 32 32" aria-hidden="true">
        <circle cx="16" cy="16" r="11" fill="none" stroke="var(--accent-soft-strong)" strokeWidth="5" />
        <path d="M16 5 A11 11 0 0 1 26.4 19.6" fill="none" stroke="var(--accent)" strokeWidth="5" strokeLinecap="round" />
        <circle cx="16" cy="16" r="3.2" fill="var(--ink)" />
      </svg>
      {withText && <span className="logo-text">SubMonitor</span>}
    </span>
  )
}

/** Kwota - w trybie prywatnym rozmyta (klasa .amount). */
export function Amount({ value, strong, className }: { value: MoneyValue; strong?: boolean; className?: string }) {
  const { money } = useI18n()
  const text = money(value.amount, value.currency)
  const cls = ['amount', strong ? 'amount-strong' : '', className ?? ''].filter(Boolean).join(' ')
  return <span className={cls}>{text}</span>
}

const AVATAR_TONES = 8

/** Awatar usługi: inicjały na kolorze wyliczonym z nazwy (bez logotypów marek). */
export function ServiceAvatar({ name, size = 36, muted }: { name: string; size?: number; muted?: boolean }) {
  return (
    <span
      className={`service-avatar tone-${hashIndex(name, AVATAR_TONES)}${muted ? ' is-muted' : ''}`}
      style={{ width: size, height: size, fontSize: Math.round(size * 0.36) }}
      aria-hidden="true"
    >
      {initials(name)}
    </span>
  )
}

export function StatusBadge({ status }: { status: SubscriptionStatus }) {
  const { t } = useI18n()
  return (
    <span className={`badge ${status === 'ACTIVE' ? 'badge-ok' : 'badge-muted'}`}>
      {status === 'ACTIVE' ? t('subs.status.ACTIVE') : t('subs.status.PAUSED')}
    </span>
  )
}

export function Spinner({ label }: { label?: string }) {
  const { t } = useI18n()
  return (
    <div className="spinner-wrap" role="status">
      <span className="spinner" aria-hidden="true" />
      <span className="sr-only">{label ?? t('common.loading')}</span>
    </div>
  )
}

export function EmptyState(props: { icon: IconName; title: string; text?: ReactNode; action?: ReactNode }) {
  return (
    <div className="empty">
      <span className="empty-icon">
        <Icon name={props.icon} size={26} />
      </span>
      <h3>{props.title}</h3>
      {props.text && <p>{props.text}</p>}
      {props.action}
    </div>
  )
}

export function ErrorBox({ message, onRetry }: { message: string; onRetry?: () => void }) {
  const { t } = useI18n()
  return (
    <div className="alert alert-error" role="alert">
      <Icon name="alert" />
      <span>{message}</span>
      {onRetry && (
        <button type="button" className="btn btn-small" onClick={onRetry}>
          {t('common.retry')}
        </button>
      )}
    </div>
  )
}

/** Pole formularza z etykietą, podpowiedzią i komunikatem błędu (aria-describedby). */
export function Field(props: {
  label: string
  hint?: ReactNode
  error?: string
  children: (id: string, describedBy: string | undefined) => ReactNode
  className?: string
  id?: string
}) {
  const generated = useId()
  const id = props.id ?? generated
  const hintId = `${id}-hint`
  const errId = `${id}-err`
  const describedBy = [props.hint ? hintId : '', props.error ? errId : ''].filter(Boolean).join(' ') || undefined
  return (
    <div className={`field${props.error ? ' has-error' : ''}${props.className ? ` ${props.className}` : ''}`}>
      <label htmlFor={id}>{props.label}</label>
      {props.children(id, describedBy)}
      {props.hint && !props.error && (
        <p className="field-hint" id={hintId}>
          {props.hint}
        </p>
      )}
      {props.error && (
        <p className="field-error" id={errId} role="alert">
          {props.error}
        </p>
      )}
    </div>
  )
}

/** Przełącznik kilku opcji (np. okres, widok). */
export function Segmented<T extends string>(props: { value: T; options: { value: T; label: string }[]; onChange: (v: T) => void; label: string }) {
  return (
    <div className="segmented" role="group" aria-label={props.label}>
      {props.options.map((o) => (
        <button key={o.value} type="button" className={o.value === props.value ? 'active' : ''} aria-pressed={o.value === props.value} onClick={() => props.onChange(o.value)}>
          {o.label}
        </button>
      ))}
    </div>
  )
}

export function Pagination({ page, pages, onPage }: { page: number; pages: number; onPage: (p: number) => void }) {
  const { t } = useI18n()
  if (pages <= 1) return null
  return (
    <nav className="pagination" aria-label={t('common.pagination')}>
      <button type="button" className="btn btn-small" disabled={page <= 1} onClick={() => onPage(page - 1)} aria-label={t('common.prevPage')}>
        <Icon name="chevronLeft" />
      </button>
      <span>{t('common.pageOf', { page, pages })}</span>
      <button type="button" className="btn btn-small" disabled={page >= pages} onClick={() => onPage(page + 1)} aria-label={t('common.nextPage')}>
        <Icon name="chevronRight" />
      </button>
    </nav>
  )
}

/** Nagłówek strony panelu: tytuł, opis i akcje po prawej. */
export function PageHeader(props: { title: string; lead?: ReactNode; actions?: ReactNode; back?: ReactNode }) {
  return (
    <header className="page-header">
      <div>
        {props.back}
        <h1>{props.title}</h1>
        {props.lead && <p className="page-lead">{props.lead}</p>}
      </div>
      {props.actions && <div className="page-actions">{props.actions}</div>}
    </header>
  )
}
