// Subskrypcje współdzielone: edytor podziału kosztów (formularz właściciela)
// i drobne elementy widoków (status zaproszenia, oznaczenie "wspólna").
import type { ReactNode } from 'react'
import type { Member, MemberStatus, Subscription } from '../../api/types'
import type { I18n } from '../../i18n/I18nProvider'
import { useI18n } from '../../i18n/I18nProvider'
import { fieldError } from '../../lib/errors'
import { Icon } from '../ui/Icon'

export interface MemberRow {
  key: string
  email: string
  share: string // tekst z pola, np. "33,5"
  canEdit: boolean
  reinvite: boolean
  /** Status zapisany na serwerze (brak = nowa osoba na liście). */
  status?: MemberStatus
}

export interface SharingState {
  enabled: boolean
  ownerShare: string
  members: MemberRow[]
}

let seq = 0
const nextKey = () => `m${++seq}`

export function parsePercent(v: string): number | null {
  const n = Number(v.replace(',', '.').trim())
  return v.trim() === '' || Number.isNaN(n) ? null : n
}

/** Format procentu do pola: bez zbędnych zer, przecinek w PL. */
export function formatPercent(n: number, lang: string): string {
  const s = String(Math.round(n * 100) / 100)
  return lang === 'pl' ? s.replace('.', ',') : s
}

export function initialSharing(src: Subscription | undefined, lang: string): SharingState {
  if (!src || !src.shared) return { enabled: false, ownerShare: '100', members: [] }
  return {
    enabled: true,
    ownerShare: formatPercent(src.ownerShare, lang),
    members: src.members.map((m) => ({ key: nextKey(), email: m.email, share: formatPercent(m.share, lang), canEdit: m.canEdit, reinvite: false, status: m.status })),
  }
}

/** Suma udziałów w punktach bazowych (unika błędów zaokrągleń 33,33 + …). */
export function shareSum(st: SharingState): number {
  let sum = Math.round((parsePercent(st.ownerShare) ?? 0) * 100)
  for (const m of st.members) sum += Math.round((parsePercent(m.share) ?? 0) * 100)
  return sum
}

export function MemberStatusBadge({ status }: { status: MemberStatus }) {
  const { t } = useI18n()
  const cls = status === 'ACCEPTED' ? 'badge-ok' : status === 'REJECTED' ? 'badge-danger' : 'badge-warn'
  return <span className={`badge ${cls}`}>{t(`sharing.status.${status}`)}</span>
}

export function SharedBadge({ s }: { s: Subscription }) {
  const { t } = useI18n()
  if (!s.shared) return null
  const text = s.role === 'OWNER' ? t('sharing.badge.owner', { count: s.members.length }) : t('sharing.badge.member', { owner: s.ownerEmail })
  return (
    <span className="badge badge-shared" title={text}>
      <Icon name="users" size={13} /> {s.role === 'OWNER' ? t('sharing.badge.shared') : t('sharing.badge.fromOther')}
    </span>
  )
}

/** Edytor podziału kosztów - widoczny tylko dla właściciela subskrypcji. */
export function SharingEditor(props: {
  value: SharingState
  onChange: (v: SharingState) => void
  amountText: (percent: number) => string
  error: unknown
  i18n: I18n
}) {
  const { value: st, onChange, amountText, error, i18n } = props
  const { t, lang } = i18n
  const sum = shareSum(st)
  const sumOk = sum === 10000
  const set = (patch: Partial<SharingState>) => onChange({ ...st, ...patch })
  const setMember = (key: string, patch: Partial<MemberRow>) => set({ members: st.members.map((m) => (m.key === key ? { ...m, ...patch } : m)) })

  const splitEvenly = () => {
    const n = st.members.length + 1
    const each = Math.floor(10000 / n)
    const owner = 10000 - each * (n - 1) // reszta z zaokrąglenia zostaje u właściciela
    set({ ownerShare: formatPercent(owner / 100, lang), members: st.members.map((m) => ({ ...m, share: formatPercent(each / 100, lang) })) })
  }
  const addMember = () => {
    const members = [...st.members, { key: nextKey(), email: '', share: '', canEdit: false, reinvite: false }]
    set({ members })
    window.setTimeout(() => document.getElementById(`share-email-${members.length - 1}`)?.focus(), 0)
  }
  const toggle = (enabled: boolean) => {
    if (enabled && st.members.length === 0) {
      onChange({ enabled, ownerShare: '50', members: [{ key: nextKey(), email: '', share: '50', canEdit: false, reinvite: false }] })
    } else onChange({ ...st, enabled })
  }

  const fe = (f: string) => fieldError(error, f, i18n)
  const owner = parsePercent(st.ownerShare)

  return (
    <fieldset className="sharing span-2">
      <legend className="field-label">{t('sharing.title')}</legend>
      <label className="check">
        <input type="checkbox" checked={st.enabled} onChange={(e) => toggle(e.target.checked)} />
        <span>{t('sharing.enable')}</span>
      </label>
      {!st.enabled ? (
        <p className="field-hint">{t('sharing.hint')}</p>
      ) : (
        <>
          <p className="field-hint">{t('sharing.howItWorks')}</p>
          <div className="share-rows" role="table" aria-label={t('sharing.title')}>
            <div className="share-row share-head" role="row">
              <span role="columnheader">{t('sharing.cols.person')}</span>
              <span role="columnheader">{t('sharing.cols.share')}</span>
              <span role="columnheader" className="num">
                {t('sharing.cols.amount')}
              </span>
              <span role="columnheader">{t('sharing.cols.status')}</span>
              <span role="columnheader">
                <span className="sr-only">{t('common.actions')}</span>
              </span>
            </div>
            <div className="share-row is-owner" role="row">
              <span role="cell" className="share-person">
                <Icon name="user" size={16} /> {t('sharing.you')}
              </span>
              <span role="cell" className="share-input">
                <input
                  inputMode="decimal"
                  value={st.ownerShare}
                  onChange={(e) => set({ ownerShare: e.target.value })}
                  aria-label={t('sharing.ownerShare')}
                  aria-invalid={!!fe('ownerShare') || undefined}
                />
                <span aria-hidden="true">%</span>
              </span>
              <span role="cell" className="num muted">
                {owner !== null ? amountText(owner) : '-'}
              </span>
              <span role="cell">
                <span className="badge badge-muted">{t('sharing.owner')}</span>
              </span>
              <span role="cell" />
            </div>
            {st.members.map((m, i) => {
              const errEmail = fe(`members.${i}.email`)
              const errShare = fe(`members.${i}.share`)
              const p = parsePercent(m.share)
              return (
                <div key={m.key} className="share-row" role="row">
                  <span role="cell" className="share-person">
                    <input
                      id={`share-email-${i}`}
                      type="email"
                      value={m.email}
                      disabled={!!m.status}
                      onChange={(e) => setMember(m.key, { email: e.target.value })}
                      placeholder={t('sharing.emailPlaceholder')}
                      aria-label={t('sharing.email', { n: i + 1 })}
                      aria-invalid={!!errEmail || undefined}
                      autoComplete="off"
                    />
                    <label className="check check-small">
                      <input type="checkbox" checked={m.canEdit} onChange={(e) => setMember(m.key, { canEdit: e.target.checked })} />
                      <span>{t('sharing.canEdit')}</span>
                    </label>
                    {(errEmail || errShare) && (
                      <span className="field-error" role="alert">
                        {errEmail || errShare}
                      </span>
                    )}
                  </span>
                  <span role="cell" className="share-input">
                    <input inputMode="decimal" value={m.share} onChange={(e) => setMember(m.key, { share: e.target.value })} aria-label={t('sharing.memberShare', { n: i + 1 })} aria-invalid={!!errShare || undefined} />
                    <span aria-hidden="true">%</span>
                  </span>
                  <span role="cell" className="num muted">
                    {p !== null ? amountText(p) : '-'}
                  </span>
                  <span role="cell" className="share-status">
                    {m.status ? <MemberStatusBadge status={m.status} /> : <span className="badge badge-muted">{t('sharing.status.NEW')}</span>}
                    {m.status === 'REJECTED' && (
                      <label className="check check-small">
                        <input type="checkbox" checked={m.reinvite} onChange={(e) => setMember(m.key, { reinvite: e.target.checked })} />
                        <span>{t('sharing.reinvite')}</span>
                      </label>
                    )}
                  </span>
                  <span role="cell">
                    <button type="button" className="icon-btn" onClick={() => set({ members: st.members.filter((x) => x.key !== m.key) })} aria-label={t('sharing.remove', { email: m.email || String(i + 1) })}>
                      <Icon name="x" size={16} />
                    </button>
                  </span>
                </div>
              )
            })}
          </div>
          <div className="share-foot">
            <button type="button" className="btn btn-small" onClick={addMember} disabled={st.members.length >= 10}>
              <Icon name="plus" size={16} /> {t('sharing.add')}
            </button>
            <button type="button" className="btn btn-small" onClick={splitEvenly} disabled={st.members.length === 0}>
              {t('sharing.even')}
            </button>
            <span className={sumOk ? 'share-sum ok' : 'share-sum bad'} aria-live="polite">
              <Icon name={sumOk ? 'check' : 'alert'} size={15} /> {t('sharing.sum', { sum: formatPercent(sum / 100, lang) })}
            </span>
          </div>
          {fe('ownerShare') && <p className="field-error">{fe('ownerShare')}</p>}
          {fe('members') && <p className="field-error">{fe('members')}</p>}
        </>
      )}
    </fieldset>
  )
}

/** Lista uczestników (szczegóły subskrypcji) - tylko do odczytu. */
export function MembersList({ s }: { s: Subscription }) {
  const { t, money, date } = useI18n()
  const amount = (share: number) => money((s.price.amount * share) / 100, s.price.currency)
  const row = (label: ReactNode, share: number, status: ReactNode, m?: Member) => (
    <li className="member" key={m?.email ?? 'owner'}>
      <span className="member-who">{label}</span>
      <span className="member-share">
        {share}% · {amount(share)}
      </span>
      <span className="member-status">{status}</span>
      {m && <span className="member-date muted small">{m.respondedAt ? t('sharing.respondedAt', { date: date(m.respondedAt) }) : t('sharing.invitedAt', { date: date(m.invitedAt) })}</span>}
    </li>
  )
  return (
    <ul className="members">
      {row(
        <>
          <Icon name="user" size={15} /> {s.role === 'OWNER' ? t('sharing.you') : s.ownerEmail}
        </>,
        s.ownerShare,
        <span className="badge badge-muted">{t('sharing.owner')}</span>,
      )}
      {s.members.map((m) =>
        row(
          <>
            {m.email}
            {m.canEdit && <span className="muted small"> · {t('sharing.canEditShort')}</span>}
          </>,
          m.share,
          <MemberStatusBadge status={m.status} />,
          m,
        ),
      )}
    </ul>
  )
}
