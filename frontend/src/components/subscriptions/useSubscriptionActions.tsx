// Akcje na subskrypcji wspólne dla listy i szczegółów: wstrzymaj, wznów
// (z wyborem daty), usuń (z potwierdzeniem), duplikuj, zrezygnuj z udziału.
import { useState } from 'react'
import type { Subscription } from '../../api/types'
import { useAuth } from '../../auth/AuthContext'
import { useI18n } from '../../i18n/I18nProvider'
import { errorMessage } from '../../lib/errors'
import { todayISO } from '../../lib/format'
import { useRouter } from '../../router/Router'
import { Modal, useFeedback } from '../ui/Feedback'
import { Field } from '../ui/Primitives'

export function useSubscriptionActions(onChanged: (s: Subscription | null, id: string) => void) {
  const i18n = useI18n()
  const { t } = i18n
  const { api } = useAuth()
  const { toast, confirm } = useFeedback()
  const { navigate } = useRouter()
  const [resuming, setResuming] = useState<Subscription | null>(null)

  const pause = async (s: Subscription) => {
    try {
      const updated = await api.subscriptions.pause(s.id)
      toast(t('subs.toast.paused', { name: s.name }))
      onChanged(updated, s.id)
    } catch (err) {
      toast(errorMessage(err, i18n), 'error')
    }
  }

  const remove = async (s: Subscription) => {
    const ok = await confirm({
      title: t('subs.delete.title', { name: s.name }),
      body: s.shared ? `${t('subs.delete.text')} ${t('sharing.deleteNote')}` : t('subs.delete.text'),
      confirmLabel: t('subs.delete.confirm'),
      danger: true,
    })
    if (!ok) return false
    try {
      await api.subscriptions.remove(s.id)
      toast(t('subs.toast.deleted', { name: s.name }))
      onChanged(null, s.id)
      return true
    } catch (err) {
      toast(errorMessage(err, i18n), 'error')
      return false
    }
  }

  // uczestnik rezygnuje z subskrypcji współdzielonej (= odrzucenie udziału)
  const leave = async (s: Subscription) => {
    const ok = await confirm({
      title: t('sharing.leaveConfirm.title', { name: s.name }),
      body: t('sharing.leaveConfirm.text', { owner: s.ownerEmail }),
      confirmLabel: t('sharing.leave'),
      danger: true,
    })
    if (!ok) return false
    try {
      const updated = await api.subscriptions.respond(s.id, false)
      toast(t('sharing.invitations.rejected', { name: s.name }))
      onChanged(updated, s.id)
      return true
    } catch (err) {
      toast(errorMessage(err, i18n), 'error')
      return false
    }
  }

  const duplicate = (s: Subscription) => navigate(`/panel/subscriptions/new?copy=${encodeURIComponent(s.id)}`)

  const resumeDialog = resuming && (
    <ResumeDialog
      sub={resuming}
      onClose={() => setResuming(null)}
      onDone={(updated) => {
        setResuming(null)
        toast(t('subs.toast.resumed', { name: updated.name }))
        onChanged(updated, updated.id)
      }}
    />
  )

  return { pause, resume: setResuming, remove, leave, duplicate, resumeDialog }
}

function ResumeDialog({ sub, onClose, onDone }: { sub: Subscription; onClose: () => void; onDone: (s: Subscription) => void }) {
  const i18n = useI18n()
  const { t } = i18n
  const { api } = useAuth()
  const [date, setDate] = useState(todayISO())
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const submit = async () => {
    setBusy(true)
    setError(null)
    try {
      onDone(await api.subscriptions.resume(sub.id, date))
    } catch (err) {
      setError(errorMessage(err, i18n))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal title={t('subs.resume.title', { name: sub.name })} onClose={onClose} size="small">
      <p className="modal-text">{t('subs.resume.text')}</p>
      <Field label={t('subs.resume.date')} error={error ?? undefined}>
        {(id) => <input id={id} type="date" value={date} onChange={(e) => setDate(e.target.value)} />}
      </Field>
      <div className="modal-actions">
        <button type="button" className="btn" onClick={onClose}>
          {t('common.cancel')}
        </button>
        <button type="button" className="btn btn-primary" onClick={submit} disabled={busy || !date}>
          {t('subs.actions.resume')}
        </button>
      </div>
    </Modal>
  )
}
