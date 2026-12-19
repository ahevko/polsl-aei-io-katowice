// Dziennik systemowy, podgląd symulatora e-mail i ustawienia konta
// administratora.
import { useState } from 'react'
import type { SystemEvent } from '../../api/types'
import { useAuth } from '../../auth/AuthContext'
import { ThemeSwitcher } from '../../components/layout/Switchers'
import { Icon } from '../../components/ui/Icon'
import { EmptyState, ErrorBox, PageHeader, Segmented, Spinner } from '../../components/ui/Primitives'
import { useDocumentTitle, useResource } from '../../hooks/useResource'
import { useI18n } from '../../i18n/I18nProvider'
import { errorMessage } from '../../lib/errors'
import { PasswordSection, SessionsSection } from '../app/SettingsPage'

export function AdminLogsPage() {
  const i18n = useI18n()
  const { t, dateTime } = i18n
  const { api } = useAuth()
  useDocumentTitle(t('nav.admin.logs'))
  const [level, setLevel] = useState<'' | SystemEvent['level']>('')
  const events = useResource(() => api.admin.events(level), [api, level])
  return (
    <>
      <PageHeader
        title={t('nav.admin.logs')}
        lead={t('admin.logs.lead')}
        actions={
          <button type="button" className="btn" onClick={() => void events.reload()}>
            <Icon name="refresh" /> {t('admin.logs.refresh')}
          </button>
        }
      />
      <div className="toolbar">
        <Segmented
          value={level}
          onChange={setLevel}
          label={t('admin.logs.level')}
          options={[
            { value: '', label: t('admin.logs.all') },
            { value: 'INFO', label: 'INFO' },
            { value: 'WARN', label: 'WARN' },
            { value: 'ERROR', label: 'ERROR' },
          ]}
        />
      </div>
      {events.error ? (
        <ErrorBox message={errorMessage(events.error, i18n)} onRetry={events.reload} />
      ) : !events.data ? (
        <Spinner />
      ) : events.data.length === 0 ? (
        <div className="panel">
          <EmptyState icon="file" title={t('admin.logs.none')} />
        </div>
      ) : (
        <div className="table-wrap">
          <table className="table table-compact logs">
            <thead>
              <tr>
                <th scope="col">{t('admin.logs.time')}</th>
                <th scope="col">{t('admin.logs.level')}</th>
                <th scope="col">{t('admin.logs.kind')}</th>
                <th scope="col">{t('admin.logs.actor')}</th>
                <th scope="col">{t('admin.logs.message')}</th>
              </tr>
            </thead>
            <tbody>
              {events.data.map((e) => (
                <tr key={e.id}>
                  <td className="nowrap">{dateTime(e.at)}</td>
                  <td>
                    <span className={`badge level-${e.level.toLowerCase()}`}>{e.level}</span>
                  </td>
                  <td>
                    <code>{e.kind}</code>
                  </td>
                  <td>{e.actor || '-'}</td>
                  <td>{e.message}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <p className="muted small">{t('admin.logs.retention')}</p>
    </>
  )
}

export function AdminEmailPage() {
  const i18n = useI18n()
  const { t, dateTime } = i18n
  const { api } = useAuth()
  useDocumentTitle(t('nav.admin.email'))
  const stats = useResource(() => api.admin.stats(), [api])
  const outbox = useResource(() => api.admin.outbox(), [api])
  const smtp = stats.data?.emailMode === 'smtp'
  return (
    <>
      <PageHeader
        title={t('nav.admin.email')}
        lead={smtp ? t('admin.email.smtpLead') : t('admin.email.lead')}
        actions={
          <button type="button" className="btn" onClick={() => void outbox.reload()}>
            <Icon name="refresh" /> {t('admin.logs.refresh')}
          </button>
        }
      />
      {outbox.error ? (
        <ErrorBox message={errorMessage(outbox.error, i18n)} onRetry={outbox.reload} />
      ) : !outbox.data ? (
        <Spinner />
      ) : outbox.data.length === 0 ? (
        <div className="panel">
          <EmptyState icon="mail" title={smtp ? t('admin.email.smtp') : t('admin.email.none')} />
        </div>
      ) : (
        <ul className="mail-list">
          {outbox.data.map((m, i) => (
            <li key={`${m.sentAt}-${i}`}>
              <details>
                <summary>
                  <strong>{m.subject}</strong>
                  <span className="muted small">
                    {m.to} {dateTime(m.sentAt)}
                  </span>
                </summary>
                <pre className="mail-body">{m.body}</pre>
              </details>
            </li>
          ))}
        </ul>
      )}
      <p className="muted small">{t('admin.email.note')}</p>
    </>
  )
}

export function AdminAccountPage() {
  const { t } = useI18n()
  const { user } = useAuth()
  useDocumentTitle(t('nav.admin.account'))
  return (
    <>
      <PageHeader title={t('nav.admin.account')} lead={t('admin.account.lead')} />
      <section className="panel settings-section">
        <h2>{t('settings.profile.account')}</h2>
        <dl className="facts">
          <div>
            <dt>{t('auth.email')}</dt>
            <dd>{user?.email}</dd>
          </div>
          <div>
            <dt>{t('admin.users.role')}</dt>
            <dd>
              <span className="badge badge-accent">{t('admin.users.roles.ADMIN')}</span>
            </dd>
          </div>
        </dl>
        <p className="muted small">{t('admin.account.separation')}</p>
        <div className="settings-row">
          <span>{t('theme.label')}</span>
          <ThemeSwitcher />
        </div>
      </section>
      <PasswordSection />
      <SessionsSection />
    </>
  )
}
