// Logowanie, rejestracja i reset hasła (diagram "Uwierzytelnianie i konto
// użytkownika": Zaloguj się, Zarejestruj konto, Zresetuj hasło).
import { useState } from 'react'
import type { FormEvent } from 'react'
import { ApiError } from '../../api/httpClient'
import { homeFor, useAuth } from '../../auth/AuthContext'
import { Icon } from '../../components/ui/Icon'
import { PasswordInput } from '../../components/ui/Inputs'
import { Field } from '../../components/ui/Primitives'
import { useDocumentTitle } from '../../hooks/useResource'
import { useI18n } from '../../i18n/I18nProvider'
import { errorMessage, fieldError } from '../../lib/errors'
import { Link, useRouter } from '../../router/Router'

/** Bezpieczny adres powrotu - tylko ścieżki wewnątrz aplikacji. */
function safeNext(next: string | null): string | null {
  return next && next.startsWith('/') && !next.startsWith('//') ? next : null
}

export function LoginPage() {
  const i18n = useI18n()
  const { t } = i18n
  const { login, sessionExpired } = useAuth()
  const { query, navigate } = useRouter()
  const [email, setEmail] = useState(query.get('email') ?? '')
  const [password, setPassword] = useState('')
  const [remember, setRemember] = useState(false)
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  useDocumentTitle(t('auth.login.title'))

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      const u = await login(email, password, remember)
      const next = safeNext(query.get('next'))
      const allowed = next && (u.role === 'ADMIN' ? next.startsWith('/admin') : next.startsWith('/panel'))
      navigate(allowed ? next : homeFor(u), { replace: true })
    } catch (err) {
      setError(err)
      setPassword('')
    } finally {
      setBusy(false)
    }
  }

  const info = query.get('reset')
    ? t('auth.login.afterReset')
    : query.get('deleted')
      ? t('auth.login.afterDelete')
      : query.get('loggedOut')
        ? t('auth.login.afterLogout')
        : sessionExpired
          ? t('auth.login.expired')
          : null
  const locked = error instanceof ApiError && error.code === 'account_locked'

  return (
    <div className="auth-card">
      <h1>{t('auth.login.title')}</h1>
      <p className="auth-lead">{t('auth.login.lead')}</p>
      <div className="alert alert-info">
        <Icon name="info" /> <span>{t('auth.login.demo')}</span>
      </div>
      {info && (
        <div className="alert alert-info">
          <Icon name="info" /> <span>{info}</span>
        </div>
      )}
      {error !== null && (
        <div className="alert alert-error" role="alert">
          <Icon name={locked ? 'lock' : 'alert'} /> <span>{locked ? t('auth.login.locked') : errorMessage(error, i18n)}</span>
        </div>
      )}
      <form onSubmit={submit} className="form" noValidate>
        <Field label={t('auth.email')}>
          {(id) => <input id={id} type="email" autoComplete="username" value={email} onChange={(e) => setEmail(e.target.value)} required maxLength={254} autoFocus />}
        </Field>
        <Field label={t('auth.password')}>
          {(id) => <PasswordInput id={id} value={password} onChange={setPassword} autoComplete="current-password" />}
        </Field>
        <div className="form-row-between">
          <label className="check">
            <input type="checkbox" checked={remember} onChange={(e) => setRemember(e.target.checked)} />
            {t('auth.login.remember')}
          </label>
          <Link to={`/reset-password${email ? `?email=${encodeURIComponent(email)}` : ''}`}>{t('auth.login.forgot')}</Link>
        </div>
        <button type="submit" className="btn btn-primary btn-block" disabled={busy || !email || !password}>
          {busy ? t('common.wait') : t('auth.login.submit')}
        </button>
      </form>
      <p className="auth-switch">
        {t('auth.login.noAccount')} <Link to="/register">{t('auth.register.cta')}</Link>
      </p>
    </div>
  )
}

export function RegisterPage() {
  const i18n = useI18n()
  const { t } = i18n
  const { register } = useAuth()
  const { navigate } = useRouter()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  useDocumentTitle(t('auth.register.title'))

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      await register(email, password)
      navigate('/panel?welcome=1', { replace: true })
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const emailErr = fieldError(error, 'email', i18n) ?? (error instanceof ApiError && error.reason === 'email_taken' ? errorMessage(error, i18n) : undefined)
  const pwErr = fieldError(error, 'password', i18n)
  const generic = error !== null && !emailErr && !pwErr ? errorMessage(error, i18n) : null

  return (
    <div className="auth-card">
      <h1>{t('auth.register.title')}</h1>
      <p className="auth-lead">{t('auth.register.lead')}</p>
      {generic && (
        <div className="alert alert-error" role="alert">
          <Icon name="alert" /> <span>{generic}</span>
        </div>
      )}
      <form onSubmit={submit} className="form" noValidate>
        <Field label={t('auth.email')} error={emailErr}>
          {(id, d) => (
            <input id={id} type="email" autoComplete="email" value={email} onChange={(e) => setEmail(e.target.value)} required maxLength={254} aria-describedby={d} aria-invalid={!!emailErr || undefined} autoFocus />
          )}
        </Field>
        <Field label={t('auth.password')} hint={t('auth.register.passwordHint')} error={pwErr}>
          {(id, d) => <PasswordInput id={id} value={password} onChange={setPassword} autoComplete="new-password" describedBy={d} invalid={!!pwErr} showStrength />}
        </Field>
        <button type="submit" className="btn btn-primary btn-block" disabled={busy || !email || password.length < 8}>
          {busy ? t('common.wait') : t('auth.register.submit')}
        </button>
      </form>
      <p className="auth-switch">
        {t('auth.register.haveAccount')} <Link to="/login">{t('auth.login.submit')}</Link>
      </p>
    </div>
  )
}

export function ResetPasswordPage() {
  const i18n = useI18n()
  const { t } = i18n
  const { api } = useAuth()
  const { query, navigate } = useRouter()
  const [step, setStep] = useState<'email' | 'code'>('email')
  const [email, setEmail] = useState(query.get('email') ?? '')
  const [code, setCode] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  useDocumentTitle(t('auth.reset.title'))

  const requestCode = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      await api.auth.requestPasswordReset(email)
      setStep('code')
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const confirm = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      await api.auth.confirmPasswordReset(email, code.trim(), password)
      navigate(`/login?reset=1&email=${encodeURIComponent(email)}`, { replace: true })
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const codeErr = fieldError(error, 'code', i18n)
  const pwErr = fieldError(error, 'newPassword', i18n)
  const generic = error !== null && !codeErr && !pwErr ? errorMessage(error, i18n) : null

  return (
    <div className="auth-card">
      <h1>{t('auth.reset.title')}</h1>
      {generic && (
        <div className="alert alert-error" role="alert">
          <Icon name="alert" /> <span>{generic}</span>
        </div>
      )}
      {step === 'email' ? (
        <form onSubmit={requestCode} className="form" noValidate>
          <p className="auth-lead">{t('auth.reset.lead')}</p>
          <Field label={t('auth.email')}>
            {(id) => <input id={id} type="email" autoComplete="username" value={email} onChange={(e) => setEmail(e.target.value)} required autoFocus />}
          </Field>
          <button type="submit" className="btn btn-primary btn-block" disabled={busy || !email}>
            {busy ? t('common.wait') : t('auth.reset.send')}
          </button>
        </form>
      ) : (
        <form onSubmit={confirm} className="form" noValidate>
          <div className="alert alert-info">
            <Icon name="mail" /> <span>{t('auth.reset.sent', { email })}</span>
          </div>
          <Field label={t('auth.reset.code')} error={codeErr}>
            {(id, d) => (
              <input
                id={id}
                className="code-input"
                inputMode="numeric"
                autoComplete="one-time-code"
                pattern="[0-9]{6}"
                maxLength={6}
                value={code}
                onChange={(e) => setCode(e.target.value.replace(/\D/g, ''))}
                aria-describedby={d}
                aria-invalid={!!codeErr || undefined}
                autoFocus
              />
            )}
          </Field>
          <Field label={t('auth.reset.newPassword')} hint={t('auth.register.passwordHint')} error={pwErr}>
            {(id, d) => <PasswordInput id={id} value={password} onChange={setPassword} autoComplete="new-password" describedBy={d} invalid={!!pwErr} showStrength />}
          </Field>
          <button type="submit" className="btn btn-primary btn-block" disabled={busy || code.length !== 6 || password.length < 8}>
            {busy ? t('common.wait') : t('auth.reset.submit')}
          </button>
          <button type="button" className="link-btn" onClick={() => setStep('email')}>
            {t('auth.reset.again')}
          </button>
        </form>
      )}
      <p className="auth-switch">
        <Link to="/login">{t('auth.reset.back')}</Link>
      </p>
    </div>
  )
}
