// Zaproszenia do subskrypcji współdzielonych (UC "Odpowiedz na
// zaproszenie"). Przyjęta subskrypcja trafia na wykresy uczestnika
// z jego udziałem; odrzucona - właściciel dostaje powiadomienie.
import { useState } from 'react'
import type { Subscription } from '../../api/types'
import { useAuth } from '../../auth/AuthContext'
import { useDictionaries } from '../../hooks/useDictionaries'
import { useI18n } from '../../i18n/I18nProvider'
import { errorMessage } from '../../lib/errors'
import { useFeedback } from '../ui/Feedback'
import { Icon } from '../ui/Icon'
import { Amount, ServiceAvatar, cssVars } from '../ui/Primitives'

export function isInvitation(s: Subscription) {
  return s.role === 'MEMBER' && s.myStatus === 'PENDING'
}

/** Subskrypcje widoczne na liście: własne i przyjęte. */
export function isVisible(s: Subscription) {
  return s.role === 'OWNER' || s.myStatus === 'ACCEPTED'
}

export function Invitations({ items, onChanged }: { items: Subscription[]; onChanged: (s: Subscription) => void }) {
  const { t } = useI18n()
  if (items.length === 0) return null
  return (
    <section className="panel invitations" aria-labelledby="inv-title">
      <h2 id="inv-title" className="panel-title">
        <Icon name="users" /> {t('sharing.invitations.title', { count: items.length })}
      </h2>
      <ul className="invitation-list">
        {items.map((s) => (
          <InvitationItem key={s.id} s={s} onChanged={onChanged} />
        ))}
      </ul>
    </section>
  )
}

function InvitationItem({ s, onChanged }: { s: Subscription; onChanged: (s: Subscription) => void }) {
  const i18n = useI18n()
  const { t } = i18n
  const { api } = useAuth()
  const { toast } = useFeedback()
  const { categories, categoryName, categoryColor } = useDictionaries()
  const [cats, setCats] = useState<string[]>([])
  const [busy, setBusy] = useState(false)
  const reaccept = !!s.members.find((m) => m.status === 'PENDING' && m.respondedAt)

  const respond = async (accept: boolean) => {
    setBusy(true)
    try {
      const updated = await api.subscriptions.respond(s.id, accept, cats)
      toast(accept ? t('sharing.invitations.accepted', { name: s.name }) : t('sharing.invitations.rejected', { name: s.name }))
      onChanged(updated)
    } catch (err) {
      toast(errorMessage(err, i18n), 'error')
    } finally {
      setBusy(false)
    }
  }

  return (
    <li className="invitation">
      <div className="invitation-head">
        <ServiceAvatar name={s.name} size={36} />
        <div>
          <strong>
            {s.name}
            {s.typeName && <span className="muted"> · {s.typeName}</span>}
          </strong>
          <p className="muted small">
            {reaccept ? t('sharing.invitations.changed', { owner: s.ownerEmail }) : t('sharing.invitations.from', { owner: s.ownerEmail })}
          </p>
        </div>
        <div className="invitation-cost">
          <span className="muted small">{t('sharing.invitations.yourShare', { share: s.myShare })}</span>
          <Amount value={s.myPrice} strong /> <span className="muted small">/ {t(`cycleShort.${s.cycle}`)}</span>
        </div>
      </div>
      <div className="chips" role="group" aria-label={t('sharing.invitations.categories')}>
        <span className="muted small">{t('sharing.invitations.categories')}:</span>
        {categories.map((c) => (
          <button
            key={c.id}
            type="button"
            className={cats.includes(c.id) ? 'chip selected' : 'chip'}
            aria-pressed={cats.includes(c.id)}
            onClick={() => setCats((x) => (x.includes(c.id) ? x.filter((y) => y !== c.id) : [...x, c.id]))}
            style={cssVars({ '--chip-color': categoryColor(c.id) })}
          >
            <i className="chip-dot" aria-hidden="true" />
            {categoryName(c.id)}
          </button>
        ))}
      </div>
      <div className="invitation-actions">
        <button type="button" className="btn" disabled={busy} onClick={() => respond(false)}>
          <Icon name="x" size={16} /> {t('sharing.invitations.reject')}
        </button>
        <button type="button" className="btn btn-primary" disabled={busy} onClick={() => respond(true)}>
          <Icon name="check" size={16} /> {t('sharing.invitations.accept')}
        </button>
      </div>
    </li>
  )
}
