// Komunikaty dla użytkownika: powiadomienia "toast" i okno potwierdzenia.
import { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react'
import type { ReactNode } from 'react'
import { useI18n } from '../../i18n/I18nProvider'
import { Icon } from './Icon'

type ToastKind = 'success' | 'error' | 'info'

interface ToastItem {
  id: number
  kind: ToastKind
  text: string
}

interface ConfirmOptions {
  title: string
  body?: ReactNode
  confirmLabel: string
  danger?: boolean
}

interface FeedbackApi {
  toast: (text: string, kind?: ToastKind) => void
  confirm: (opts: ConfirmOptions) => Promise<boolean>
}

const FeedbackContext = createContext<FeedbackApi | null>(null)

export function FeedbackProvider({ children }: { children: ReactNode }) {
  const [toasts, setToasts] = useState<ToastItem[]>([])
  const [pending, setPending] = useState<(ConfirmOptions & { resolve: (ok: boolean) => void }) | null>(null)
  const nextId = useRef(1)

  const toast = useCallback((text: string, kind: ToastKind = 'success') => {
    const id = nextId.current++
    setToasts((list) => [...list.slice(-3), { id, kind, text }])
    window.setTimeout(() => setToasts((list) => list.filter((t) => t.id !== id)), kind === 'error' ? 7000 : 4000)
  }, [])

  const confirm = useCallback(
    (opts: ConfirmOptions) =>
      new Promise<boolean>((resolve) => {
        setPending({ ...opts, resolve })
      }),
    [],
  )

  const close = (ok: boolean) => {
    pending?.resolve(ok)
    setPending(null)
  }

  return (
    <FeedbackContext.Provider value={{ toast, confirm }}>
      {children}
      <div className="toasts" role="status" aria-live="polite">
        {toasts.map((t) => (
          <div key={t.id} className={`toast toast-${t.kind}`}>
            <Icon name={t.kind === 'error' ? 'alert' : t.kind === 'info' ? 'info' : 'check'} />
            <span>{t.text}</span>
            <button type="button" className="icon-btn" aria-label="×" onClick={() => setToasts((l) => l.filter((x) => x.id !== t.id))}>
              <Icon name="x" />
            </button>
          </div>
        ))}
      </div>
      {pending && (
        <Modal title={pending.title} onClose={() => close(false)} size="small">
          {pending.body && <div className="modal-text">{pending.body}</div>}
          <ConfirmButtons danger={pending.danger} label={pending.confirmLabel} onCancel={() => close(false)} onConfirm={() => close(true)} />
        </Modal>
      )}
    </FeedbackContext.Provider>
  )
}

function ConfirmButtons(props: { danger?: boolean; label: string; onCancel: () => void; onConfirm: () => void }) {
  const { t } = useI18n()
  return (
    <div className="modal-actions">
      <button type="button" className="btn" onClick={props.onCancel}>
        {t('common.cancel')}
      </button>
      <button type="button" className={props.danger ? 'btn btn-danger' : 'btn btn-primary'} onClick={props.onConfirm} autoFocus>
        {props.label}
      </button>
    </div>
  )
}

export function useFeedback(): FeedbackApi {
  const ctx = useContext(FeedbackContext)
  if (!ctx) throw new Error('useFeedback musi być użyte wewnątrz FeedbackProvider')
  return ctx
}

/**
 * Okno modalne oparte na elemencie <dialog> - przeglądarka sama pilnuje
 * fokusu i obsługi klawisza Esc.
 */
export function Modal(props: { title: string; onClose: () => void; children: ReactNode; size?: 'small' | 'medium' | 'large' }) {
  const ref = useRef<HTMLDialogElement>(null)
  const { t } = useI18n()
  const onClose = props.onClose
  useEffect(() => {
    const d = ref.current
    if (d && !d.open) d.showModal()
    const cancel = (e: Event) => {
      e.preventDefault()
      onClose()
    }
    d?.addEventListener('cancel', cancel)
    return () => d?.removeEventListener('cancel', cancel)
  }, [onClose])
  return (
    <dialog
      ref={ref}
      className={`modal modal-${props.size ?? 'medium'}`}
      aria-labelledby="modal-title"
      onMouseDown={(e) => {
        if (e.target === ref.current) onClose() // kliknięcie w tło
      }}
    >
      <div className="modal-head">
        <h2 id="modal-title">{props.title}</h2>
        <button type="button" className="icon-btn" aria-label={t('common.close')} onClick={onClose}>
          <Icon name="x" />
        </button>
      </div>
      <div className="modal-body">{props.children}</div>
    </dialog>
  )
}
