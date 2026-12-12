// Układ stron publicznych: nagłówek, treść i stopka z informacją o autorach.
import { useState } from 'react'
import type { ReactNode } from 'react'
import { homeFor, useAuth } from '../../auth/AuthContext'
import { useI18n } from '../../i18n/I18nProvider'
import { Link } from '../../router/Router'
import { Icon } from '../ui/Icon'
import { Logo } from '../ui/Primitives'


export function PublicLayout({ children, narrow }: { children: ReactNode; narrow?: boolean }) {
  const { t } = useI18n()
  const { user } = useAuth()
  const [open, setOpen] = useState(false)
  return (
    <div className="public">
      <a className="skip-link" href="#main">
        {t('common.skipToContent')}
      </a>
      <header className="public-header">
        <div className="public-header-inner">
          <Link to="/" className="brand" aria-label="SubMonitor - start">
            <Logo />
          </Link>
          <button type="button" className="icon-btn nav-toggle" aria-expanded={open} aria-controls="public-nav" onClick={() => setOpen((o) => !o)}>
            <Icon name={open ? 'x' : 'menu'} />
            <span className="sr-only">{t('nav.menu')}</span>
          </button>
          <nav id="public-nav" className={`public-nav${open ? ' open' : ''}`} aria-label={t('nav.main')}>
            {user ? (
              <Link to={homeFor(user)} className="btn btn-primary btn-small">
                {user.role === 'ADMIN' ? t('nav.adminPanel') : t('nav.openPanel')}
              </Link>
            ) : (
              <>
                <Link to="/login" className="btn btn-ghost btn-small">
                  {t('auth.login.submit')}
                </Link>
                <Link to="/register" className="btn btn-primary btn-small">
                  {t('auth.register.cta')}
                </Link>
              </>
            )}
          </nav>
        </div>
      </header>
      <main id="main" className={narrow ? 'public-main narrow' : 'public-main'}>
        {children}
      </main>
    </div>
  )
}
