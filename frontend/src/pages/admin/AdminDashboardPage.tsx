// Pulpit administratora: stan systemu, liczby, Worker i ostatnie ostrzeżenia.
import { useState } from 'react'
import { useAuth } from '../../auth/AuthContext'
import { useFeedback } from '../../components/ui/Feedback'
import { Icon } from '../../components/ui/Icon'
import { ErrorBox, PageHeader, Spinner } from '../../components/ui/Primitives'
import { useDocumentTitle, useResource } from '../../hooks/useResource'
import { useI18n } from '../../i18n/I18nProvider'
import { errorMessage } from '../../lib/errors'
import { Link } from '../../router/Router'

export function AdminDashboardPage() {
  const i18n = useI18n()
  const { t, dateTime, number } = i18n
  const { api } = useAuth()
  const { toast } = useFeedback()
  useDocumentTitle(t('nav.admin.dashboard'))
  const stats = useResource(() => api.admin.stats(), [api])
  const warnings = useResource(() => api.admin.events('WARN'), [api])
  const errors = useResource(() => api.admin.events('ERROR'), [api])
  const [running, setRunning] = useState(false)

  const runWorker = async () => {
    setRunning(true)
    try {
      const w = await api.admin.runWorker()
      toast(t('admin.dashboard.workerDone', { payments: w.paymentsRecorded, reminders: w.remindersSent }))
      await stats.reload()
    } catch (err) {
      toast(errorMessage(err, i18n), 'error')
    } finally {
      setRunning(false)
    }
  }

  if (stats.loading && !stats.data) return <Spinner />
  if (stats.error || !stats.data) return <ErrorBox message={errorMessage(stats.error, i18n)} onRetry={stats.reload} />
  const s = stats.data
  const issues = [...(errors.data ?? []), ...(warnings.data ?? [])].sort((a, b) => b.at.localeCompare(a.at)).slice(0, 6)

  return (
    <>
      <PageHeader title={t('nav.admin.dashboard')} lead={t('admin.dashboard.lead')} />
      <section className="stat-row">
        <Link to="/admin/users" className="stat stat-link">
          <span className="stat-label">{t('admin.dashboard.users')}</span>
          <span className="stat-value">{number(s.users)}</span>
          <span className="stat-note">{t('admin.dashboard.admins', { count: s.admins })}</span>
        </Link>
        <div className="stat">
          <span className="stat-label">{t('admin.dashboard.subscriptions')}</span>
          <span className="stat-value">{number(s.subscriptions)}</span>
        </div>
        <div className="stat">
          <span className="stat-label">{t('admin.dashboard.payments')}</span>
          <span className="stat-value">{number(s.payments)}</span>
        </div>
        <Link to="/admin/support" className={`stat stat-link${s.openTickets > 0 ? ' stat-attention' : ''}`}>
          <span className="stat-label">{t('admin.dashboard.tickets')}</span>
          <span className="stat-value">{s.openTickets}</span>
          <span className="stat-note">{t('admin.dashboard.inProgress', { count: s.inProgressTickets })}</span>
        </Link>
      </section>

      <div className="two-col">
        <section className="panel">
          <h2>{t('admin.dashboard.system')}</h2>
          <dl className="facts">
            <div>
              <dt>{t('admin.dashboard.database')}</dt>
              <dd>
                <span className={`status-dot ${s.databaseOk ? 'ok' : 'bad'}`} aria-hidden="true" /> {s.database} - {s.databaseOk ? t('admin.dashboard.ok') : t('admin.dashboard.down')}
              </dd>
            </div>
            <div>
              <dt>{t('admin.dashboard.email')}</dt>
              <dd>{s.emailMode === 'smtp' ? t('admin.dashboard.smtp') : t('admin.dashboard.simulator')}</dd>
            </div>
            <div>
              <dt>{t('admin.dashboard.rates')}</dt>
              <dd>
                {s.ratesSource || t('admin.dashboard.ratesManual')}
                {s.ratesUpdatedAt && <span className="muted small"> ({t('admin.dashboard.updated', { date: dateTime(s.ratesUpdatedAt) })})</span>}
              </dd>
            </div>
            <div>
              <dt>{t('admin.dashboard.version')}</dt>
              <dd>
                {s.version} <span className="muted small">({t('admin.dashboard.since', { date: dateTime(s.startedAt) })})</span>
              </dd>
            </div>
          </dl>
        </section>

        <section className="panel">
          <div className="panel-head">
            <h2>{t('admin.dashboard.worker')}</h2>
            <button type="button" className="btn btn-small" onClick={runWorker} disabled={running}>
              <Icon name="refresh" /> {running ? t('common.wait') : t('admin.dashboard.runWorker')}
            </button>
          </div>
          <p className="muted small">{t('admin.dashboard.workerNote', { minutes: s.worker.intervalMinutes })}</p>
          {s.worker.lastRun ? (
            <dl className="facts">
              <div>
                <dt>{t('admin.dashboard.lastRun')}</dt>
                <dd>{dateTime(s.worker.lastRun)}</dd>
              </div>
              <div>
                <dt>{t('admin.dashboard.recorded')}</dt>
                <dd>{s.worker.paymentsRecorded}</dd>
              </div>
              <div>
                <dt>{t('admin.dashboard.reminders')}</dt>
                <dd>{s.worker.remindersSent}</dd>
              </div>
              <div>
                <dt>{t('admin.dashboard.ratesUpdated')}</dt>
                <dd>{s.worker.ratesUpdated}</dd>
              </div>
              {s.worker.lastError && (
                <div>
                  <dt>{t('admin.dashboard.lastError')}</dt>
                  <dd className="danger-text">{s.worker.lastError}</dd>
                </div>
              )}
            </dl>
          ) : (
            <p className="muted">{t('admin.dashboard.neverRun')}</p>
          )}
        </section>
      </div>

      <section className="panel">
        <div className="panel-head">
          <h2>{t('admin.dashboard.issues')}</h2>
          <Link to="/admin/logs" className="link-more">
            {t('admin.dashboard.allLogs')}
          </Link>
        </div>
        {issues.length === 0 ? (
          <p className="muted">
            <Icon name="check" size={15} /> {t('admin.dashboard.noIssues')}
          </p>
        ) : (
          <ul className="event-list">
            {issues.map((e) => (
              <li key={e.id}>
                <span className={`badge level-${e.level.toLowerCase()}`}>{e.level}</span>
                <span className="muted small">{dateTime(e.at)}</span>
                <span>{e.message}</span>
              </li>
            ))}
          </ul>
        )}
      </section>
    </>
  )
}
