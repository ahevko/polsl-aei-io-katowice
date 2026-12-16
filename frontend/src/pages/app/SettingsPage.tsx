// Ustawienia konta (diagram "Uwierzytelnianie i konto użytkownika"):
// Ustaw walutę domyślną, Zmień hasło, Usuń konto (include: Potwierdź
// usunięcie konta) oraz "Skonfiguruj powiadomienia".
import { PersonalDictionarySection } from '../../components/settings/PersonalDictionary'
import { useEffect, useState } from 'react'
import type { FormEvent } from 'react'
import type { NotificationSettings } from '../../api/types'
import { useAuth } from '../../auth/AuthContext'
import { ThemeSwitcher } from '../../components/layout/Switchers'
import { useFeedback } from '../../components/ui/Feedback'
import { Icon } from '../../components/ui/Icon'
import { MoneyInput, PasswordInput } from '../../components/ui/Inputs'
import { Field, PageHeader, Spinner } from '../../components/ui/Primitives'
import { useDictionaries } from '../../hooks/useDictionaries'
import { useDocumentTitle, useResource } from '../../hooks/useResource'
import type { TKey } from '../../i18n/core'
import { useI18n } from '../../i18n/I18nProvider'
import { errorMessage, fieldError } from '../../lib/errors'
import { describeUserAgent } from '../../lib/format'
import { useRouter } from '../../router/Router'

type Tab = 'profile' | 'dictionary' | 'notifications' | 'security' | 'data'
const TABS: { id: Tab; label: TKey }[] = [
  { id: 'profile', label: 'settings.tabs.profile' },
  { id: 'dictionary', label: 'settings.tabs.dictionary' },
  { id: 'notifications', label: 'settings.tabs.notifications' },
  { id: 'security', label: 'settings.tabs.security' },
  { id: 'data', label: 'settings.tabs.data' },
]

export function SettingsPage() {
  const { t } = useI18n()
  const { query, setQuery } = useRouter()
  const tab = (TABS.find((x) => x.id === query.get('tab'))?.id ?? 'profile') as Tab
  useDocumentTitle(t('nav.settings'))
  return (
    <>
      <PageHeader title={t('nav.settings')} lead={t('settings.lead')} />
      <div className="tabs" role="tablist" aria-label={t('nav.settings')}>
        {TABS.map((x) => (
          <button key={x.id} type="button" role="tab" id={`tab-${x.id}`} aria-selected={tab === x.id} aria-controls={`panel-${x.id}`} className={tab === x.id ? 'tab active' : 'tab'} onClick={() => setQuery({ tab: x.id })}>
            {t(x.label)}
          </button>
        ))}
      </div>
      <div role="tabpanel" id={`panel-${tab}`} aria-labelledby={`tab-${tab}`} className="settings-panel">
        {tab === 'profile' && <ProfileSection />}
        {tab === 'dictionary' && <PersonalDictionarySection />}
        {tab === 'notifications' && <NotificationSection />}
        {tab === 'security' && (
          <>
            <PasswordSection />
            <SessionsSection />
          </>
        )}
        {tab === 'data' && <DataSection />}
      </div>
    </>
  )
}

function ProfileSection() {
  const i18n = useI18n()
  const { t, currencyName } = i18n
  const { user, api, setUser } = useAuth()
  const { toast } = useFeedback()
  const { currencies } = useDictionaries()
  const [currency, setCurrency] = useState(user?.baseCurrency ?? 'PLN')
  const [budget, setBudget] = useState<number | null>(user?.budget ? user.budget : null)
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  if (!user) return null

  const save = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      setUser(await api.account.updateSettings({ baseCurrency: currency, budget: budget ?? 0 }))
      toast(t('settings.saved'))
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <section className="panel settings-section">
        <h2>{t('settings.profile.account')}</h2>
        <dl className="facts">
          <div>
            <dt>{t('auth.email')}</dt>
            <dd>
              {user.email}
            </dd>
          </div>
          <div>
            <dt>{t('settings.profile.since')}</dt>
            <dd>{i18n.date(user.createdAt.slice(0, 10))}</dd>
          </div>
        </dl>
      </section>
      <form className="panel settings-section form" onSubmit={save}>
        <h2>{t('settings.profile.money')}</h2>
        <Field label={t('settings.profile.currency')} hint={t('settings.profile.currencyHint')} error={fieldError(error, 'currency', i18n)}>
          {(id, d) => (
            <select id={id} value={currency} onChange={(e) => setCurrency(e.target.value)} aria-describedby={d}>
              {currencies.map((c) => (
                <option key={c.code} value={c.code}>
                  {c.code} - {currencyName(c.code)}
                </option>
              ))}
            </select>
          )}
        </Field>
        <Field label={t('settings.profile.budget')} hint={t('settings.profile.budgetHint')} error={fieldError(error, 'budget', i18n)}>
          {(id, d) => <MoneyInput id={id} value={budget} onChange={setBudget} currency={currency} describedBy={d} placeholder={t('settings.profile.budgetNone')} />}
        </Field>
        {error !== null && !fieldError(error, 'currency', i18n) && !fieldError(error, 'budget', i18n) && <p className="field-error">{errorMessage(error, i18n)}</p>}
        <div className="form-actions">
          <button type="submit" className="btn btn-primary" disabled={busy}>
            {t('common.save')}
          </button>
        </div>
      </form>
      <section className="panel settings-section">
        <h2>{t('settings.profile.appearance')}</h2>
        <div className="settings-row">
          <span>{t('theme.label')}</span>
          <ThemeSwitcher />
        </div>
      </section>
    </>
  )
}

function NotificationSection() {
  const i18n = useI18n()
  const { t } = i18n
  const { api } = useAuth()
  const { toast } = useFeedback()
  const loaded = useResource(() => api.account.notificationSettings(), [api])
  const [s, setS] = useState<NotificationSettings | null>(null)
  const [error, setError] = useState<unknown>(null)
  useEffect(() => {
    if (loaded.data) setS(loaded.data)
  }, [loaded.data])
  if (!s) return <Spinner />

  const toggleDay = (d: number) =>
    setS((x) => (x ? { ...x, daysBefore: x.daysBefore.includes(d) ? x.daysBefore.filter((v) => v !== d) : [...x.daysBefore, d].sort((a, b) => b - a) } : x))

  const save = async (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    try {
      setS(await api.account.updateNotificationSettings(s))
      toast(t('settings.saved'))
    } catch (err) {
      setError(err)
    }
  }

  const days = [1, 2, 3, 5, 7, 14]
  return (
    <form className="panel settings-section form" onSubmit={save}>
      <h2>{t('settings.notifications.title')}</h2>
      <label className="switch-row">
        <input type="checkbox" role="switch" checked={s.enabled} onChange={(e) => setS({ ...s, enabled: e.target.checked })} />
        <span>
          <strong>{t('settings.notifications.enabled')}</strong>
          <span className="muted small">{t('settings.notifications.enabledHint')}</span>
        </span>
      </label>
      <fieldset disabled={!s.enabled} className="fieldset">
        <legend>{t('settings.notifications.channels')}</legend>
        <label className="check">
          <input type="checkbox" checked={s.email} onChange={(e) => setS({ ...s, email: e.target.checked })} />
          <Icon name="mail" size={16} /> {t('settings.notifications.email')}
        </label>
        <label className="check">
          <input type="checkbox" checked={s.push} onChange={(e) => setS({ ...s, push: e.target.checked })} />
          <Icon name="bell" size={16} /> {t('settings.notifications.push')}
        </label>
      </fieldset>
      <fieldset disabled={!s.enabled} className="fieldset">
        <legend>{t('settings.notifications.when')}</legend>
        <div className="chips">
          {days.map((d) => (
            <button key={d} type="button" className={s.daysBefore.includes(d) ? 'chip selected' : 'chip'} aria-pressed={s.daysBefore.includes(d)} onClick={() => toggleDay(d)} disabled={!s.daysBefore.includes(d) && s.daysBefore.length >= 3}>
              {t('settings.notifications.daysBefore', { count: d })}
            </button>
          ))}
        </div>
        <p className="field-hint">{t('settings.notifications.max')}</p>
      </fieldset>
      {error !== null && <p className="field-error">{errorMessage(error, i18n)}</p>}
      <div className="form-actions">
        <button type="submit" className="btn btn-primary">
          {t('common.save')}
        </button>
      </div>
    </form>
  )
}

export function PasswordSection() {
  const i18n = useI18n()
  const { t } = i18n
  const { api } = useAuth()
  const { toast } = useFeedback()
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  const save = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      await api.account.changePassword(current, next)
      setCurrent('')
      setNext('')
      toast(t('settings.password.changed'))
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }
  const curErr = fieldError(error, 'currentPassword', i18n)
  const newErr = fieldError(error, 'newPassword', i18n)
  return (
    <form className="panel settings-section form" onSubmit={save}>
      <h2>{t('settings.password.title')}</h2>
      <p className="muted small">{t('settings.password.note')}</p>
      <Field label={t('settings.password.current')} error={curErr}>
        {(id, d) => <PasswordInput id={id} value={current} onChange={setCurrent} autoComplete="current-password" describedBy={d} invalid={!!curErr} />}
      </Field>
      <Field label={t('settings.password.new')} hint={t('auth.register.passwordHint')} error={newErr}>
        {(id, d) => <PasswordInput id={id} value={next} onChange={setNext} autoComplete="new-password" describedBy={d} invalid={!!newErr} showStrength />}
      </Field>
      {error !== null && !curErr && !newErr && <p className="field-error">{errorMessage(error, i18n)}</p>}
      <div className="form-actions">
        <button type="submit" className="btn btn-primary" disabled={busy || !current || next.length < 8}>
          {t('settings.password.submit')}
        </button>
      </div>
    </form>
  )
}

export function SessionsSection() {
  const i18n = useI18n()
  const { t, dateTime } = i18n
  const { api } = useAuth()
  const { toast, confirm } = useFeedback()
  const sessions = useResource(() => api.account.sessions(), [api])
  const revoke = async (id: string) => {
    try {
      await api.account.revokeSession(id)
      sessions.setData((prev) => (prev ?? []).filter((s) => s.id !== id))
      toast(t('settings.sessions.revoked'))
    } catch (err) {
      toast(errorMessage(err, i18n), 'error')
    }
  }
  const revokeOthers = async () => {
    const ok = await confirm({ title: t('settings.sessions.othersTitle'), body: t('settings.sessions.othersText'), confirmLabel: t('settings.sessions.others') })
    if (!ok) return
    await api.account.revokeOtherSessions()
    sessions.setData((prev) => (prev ?? []).filter((s) => s.current))
    toast(t('settings.sessions.revoked'))
  }
  const list = sessions.data ?? []
  return (
    <section className="panel settings-section">
      <div className="panel-head">
        <h2>{t('settings.sessions.title')}</h2>
        {list.length > 1 && (
          <button type="button" className="btn btn-small" onClick={revokeOthers}>
            <Icon name="logout" /> {t('settings.sessions.others')}
          </button>
        )}
      </div>
      <p className="muted small">{t('settings.sessions.note')}</p>
      {sessions.loading && !sessions.data ? (
        <Spinner />
      ) : (
        <ul className="session-list">
          {list.map((s) => {
            const d = describeUserAgent(s.userAgent)
            return (
              <li key={s.id}>
                <Icon name={/Android|iOS/.test(d.os) ? 'phone' : 'monitor'} />
                <div>
                  <strong>
                    {d.browser || t('settings.sessions.unknown')}
                    {d.os ? `, ${d.os}` : ''}
                  </strong>
                  {s.current && <span className="badge badge-ok">{t('settings.sessions.current')}</span>}
                  <span className="muted small">
                    {t('settings.sessions.lastSeen', { date: dateTime(s.lastSeenAt) })}
                    {s.ip ? `, IP ${s.ip}` : ''}
                  </span>
                </div>
                {!s.current && (
                  <button type="button" className="btn btn-small" onClick={() => revoke(s.id)}>
                    {t('settings.sessions.revoke')}
                  </button>
                )}
              </li>
            )
          })}
        </ul>
      )}
    </section>
  )
}

function DataSection() {
  const i18n = useI18n()
  const { t } = i18n
  const { api, forget } = useAuth()
  const { navigate } = useRouter()
  const [password, setPassword] = useState('')
  const [confirmText, setConfirmText] = useState('')
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  const word = t('settings.delete.word')
  const remove = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      await api.account.deleteAccount(password)
      forget()
      navigate('/login?deleted=1', { replace: true })
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }
  return (
    <>
      <section className="panel settings-section">
        <h2>{t('settings.export.title')}</h2>
        <p>{t('settings.export.text')}</p>
        <div className="form-actions start">
          <a className="btn" href={api.account.exportUrl()} download>
            <Icon name="download" /> {t('settings.export.json')}
          </a>
          <a className="btn" href={api.payments.exportUrl()} download>
            <Icon name="download" /> {t('settings.export.csv')}
          </a>
        </div>
      </section>
      <form className="panel settings-section danger-zone form" onSubmit={remove}>
        <h2>{t('settings.delete.title')}</h2>
        <p>{t('settings.delete.text')}</p>
        <Field label={t('settings.delete.password')} error={fieldError(error, 'password', i18n)}>
          {(id, d) => <PasswordInput id={id} value={password} onChange={setPassword} autoComplete="current-password" describedBy={d} invalid={!!fieldError(error, 'password', i18n)} />}
        </Field>
        <Field label={t('settings.delete.confirm', { word })}>
          {(id) => <input id={id} value={confirmText} onChange={(e) => setConfirmText(e.target.value)} autoComplete="off" />}
        </Field>
        {error !== null && !fieldError(error, 'password', i18n) && <p className="field-error">{errorMessage(error, i18n)}</p>}
        <div className="form-actions start">
          <button type="submit" className="btn btn-danger" disabled={busy || !password || confirmText.trim().toUpperCase() !== word.toUpperCase()}>
            <Icon name="trash" /> {t('settings.delete.submit')}
          </button>
        </div>
      </form>
    </>
  )
}
