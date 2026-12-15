// Powiadomienia: skrzynka w aplikacji (push) i rejestr wysłanych e-maili.
import { useState } from 'react'
import type { NotificationItem } from '../../api/types'
import { useAuth } from '../../auth/AuthContext'
import { useFeedback } from '../../components/ui/Feedback'
import { Icon } from '../../components/ui/Icon'
import { EmptyState, ErrorBox, PageHeader, Segmented, Spinner } from '../../components/ui/Primitives'
import { useDocumentTitle, useResource } from '../../hooks/useResource'
import { useI18n } from '../../i18n/I18nProvider'
import { errorMessage } from '../../lib/errors'
import { Link } from '../../router/Router'

function notifyCounters() {
  window.dispatchEvent(new Event('sm:notifications-changed'))
}

export function NotificationsPage() {
  const i18n = useI18n()
  const { t, dateTime } = i18n
  const { api } = useAuth()
  const { toast } = useFeedback()
  useDocumentTitle(t('nav.notifications'))
  const [channel, setChannel] = useState<'' | 'PUSH' | 'EMAIL'>('')
  const list = useResource(() => api.notifications.list({ channel, limit: 100 }), [api, channel])

  const markRead = async (n: NotificationItem) => {
    if (n.read) return
    try {
      await api.notifications.markRead(n.id)
      list.setData((prev) => (prev ? { unread: Math.max(prev.unread - 1, 0), items: prev.items.map((x) => (x.id === n.id ? { ...x, read: true } : x)) } : prev!))
      notifyCounters()
    } catch (err) {
      toast(errorMessage(err, i18n), 'error')
    }
  }

  const readAll = async () => {
    await api.notifications.markAllRead()
    list.setData((prev) => ({ unread: 0, items: (prev?.items ?? []).map((x) => ({ ...x, read: true })) }))
    notifyCounters()
  }

  // na czas prac nad prototypem: Worker na żądanie (rozliczenie płatności i przypomnienia)
  const runWorker = async () => {
    try {
      const r = await api.dev.runWorker()
      toast(t('notifications.devWorkerDone', { payments: r.paymentsRecorded, reminders: r.remindersSent }), 'info')
      void list.reload()
      notifyCounters()
    } catch (err) {
      toast(errorMessage(err, i18n), 'error')
    }
  }

  const items = list.data?.items ?? []
  return (
    <>
      <PageHeader
        title={t('nav.notifications')}
        lead={t('notifications.lead')}
        actions={
          <>
            <button type="button" className="btn" onClick={runWorker} title={t('notifications.devWorkerHint')}>
              <Icon name="refresh" /> {t('notifications.devWorker')}
            </button>
            {(list.data?.unread ?? 0) > 0 && (
              <button type="button" className="btn" onClick={readAll}>
                <Icon name="check" /> {t('notifications.readAll')}
              </button>
            )}
            <Link to="/panel/settings?tab=notifications" className="btn">
              <Icon name="sliders" /> {t('notifications.settings')}
            </Link>
          </>
        }
      />
      <div className="toolbar">
        <Segmented
          value={channel}
          onChange={setChannel}
          label={t('notifications.channel')}
          options={[
            { value: '', label: t('notifications.all') },
            { value: 'PUSH', label: t('notifications.inApp') },
            { value: 'EMAIL', label: t('notifications.email') },
          ]}
        />
      </div>
      {list.error ? (
        <ErrorBox message={errorMessage(list.error, i18n)} onRetry={list.reload} />
      ) : list.loading && !list.data ? (
        <Spinner />
      ) : items.length === 0 ? (
        <div className="panel">
          <EmptyState icon="bell" title={t('notifications.emptyTitle')} text={t('notifications.emptyText')} />
        </div>
      ) : (
        <ul className="notif-list">
          {items.map((n) => (
            <li key={n.id} className={n.read ? 'notif' : 'notif unread'}>
              <span className={`notif-icon kind-${n.kind.toLowerCase()}`} aria-hidden="true">
                <Icon name={n.channel === 'EMAIL' ? 'mail' : n.kind === 'SUPPORT' ? 'message' : 'bell'} />
              </span>
              <div className="notif-body">
                <div className="notif-head">
                  <strong>{n.title}</strong>
                  <span className="muted small">
                    {n.channel === 'EMAIL' ? t('notifications.sentEmail') : t('notifications.inApp')} - {dateTime(n.sentAt)}
                  </span>
                </div>
                <p>{n.body}</p>
                <div className="notif-actions">
                  {n.subscriptionId && (
                    <Link to={`/panel/subscriptions/${n.subscriptionId}`} className="link-more">
                      {t('notifications.openSubscription')}
                    </Link>
                  )}
                  {!n.read && (
                    <button type="button" className="link-btn" onClick={() => markRead(n)}>
                      {t('notifications.markRead')}
                    </button>
                  )}
                </div>
              </div>
            </li>
          ))}
        </ul>
      )}
    </>
  )
}
