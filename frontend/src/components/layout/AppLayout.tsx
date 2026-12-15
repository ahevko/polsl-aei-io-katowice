// Układ panelu (użytkownik i administrator): menu boczne, pasek górny
// z trybem prywatnym, powiadomieniami i menu konta.
import { useCallback, useEffect, useRef, useState } from 'react'
import type { ReactNode } from 'react'
import { useAuth } from '../../auth/AuthContext'
import type { TKey } from '../../i18n/core'
import { useI18n } from '../../i18n/I18nProvider'
import { Link, useRouter } from '../../router/Router'
import { Icon } from '../ui/Icon'
import type { IconName } from '../ui/Icon'
import { Logo } from '../ui/Primitives'
import { ThemeSwitcher } from './Switchers'

export interface NavItem {
  to: string
  label: TKey
  icon: IconName
  badge?: number
  exact?: boolean
}

export const USER_NAV: NavItem[] = [
  { to: '/panel', label: 'nav.dashboard', icon: 'grid', exact: true },
  { to: '/panel/subscriptions', label: 'nav.subscriptions', icon: 'layers' },
  { to: '/panel/calendar', label: 'nav.calendar', icon: 'calendar' },
  { to: '/panel/analytics', label: 'nav.analytics', icon: 'pie' },
  { to: '/panel/history', label: 'nav.history', icon: 'receipt' },
]

export const USER_NAV_BOTTOM: NavItem[] = [
]


function isActive(item: NavItem, path: string) {
  return item.exact ? path === item.to : path === item.to || path.startsWith(item.to + '/')
}

export function AppLayout({ children, variant }: { children: ReactNode; variant: 'user' | 'admin' }) {
  const { t } = useI18n()
  const { path } = useRouter()
  const { user, api } = useAuth()
  const [menuOpen, setMenuOpen] = useState(false)
  const [unread, setUnread] = useState(0)

  // licznik nieprzeczytanych powiadomień: przy zmianie widoku i co minutę
  const refreshCounters = useCallback(() => {
    if (variant === 'user') {
      api.notifications
        .unreadCount()
        .then((r) => setUnread(r.unread))
        .catch(() => undefined)
    }
  }, [api, variant])

  useEffect(() => {
    refreshCounters()
    setMenuOpen(false)
  }, [path, refreshCounters])

  useEffect(() => {
    const id = window.setInterval(refreshCounters, 60_000)
    const onFocus = () => refreshCounters()
    window.addEventListener('focus', onFocus)
    window.addEventListener('sm:notifications-changed', onFocus)
    return () => {
      window.clearInterval(id)
      window.removeEventListener('focus', onFocus)
      window.removeEventListener('sm:notifications-changed', onFocus)
    }
  }, [refreshCounters])

  const nav = USER_NAV.map((i) => (i.to === '/panel/notifications' ? { ...i, badge: unread } : i))
  const bottom = USER_NAV_BOTTOM

  return (
    <div className={`app app-${variant}${menuOpen ? ' menu-open' : ''}`}>
      <a className="skip-link" href="#main">
        {t('common.skipToContent')}
      </a>
      <aside className="sidebar" aria-label={t('nav.main')}>
        <div className="sidebar-head">
          <Link to={variant === 'user' ? '/panel' : '/admin'} className="brand">
            <Logo />
          </Link>
                  </div>
        <nav className="sidebar-nav">
          {nav.map((item) => (
            <SideLink key={item.to} item={item} active={isActive(item, path)} />
          ))}
        </nav>
        <nav className="sidebar-nav sidebar-bottom">
          {bottom.map((item) => (
            <SideLink key={item.to} item={item} active={isActive(item, path)} />
          ))}
        </nav>
      </aside>
      <div className="sidebar-backdrop" onClick={() => setMenuOpen(false)} aria-hidden="true" />
      <div className="app-main">
        <header className="topbar">
          <button type="button" className="icon-btn nav-toggle" aria-expanded={menuOpen} onClick={() => setMenuOpen((o) => !o)}>
            <Icon name="menu" />
            <span className="sr-only">{t('nav.menu')}</span>
          </button>
          <Link to={variant === 'user' ? '/panel' : '/admin'} className="brand topbar-brand">
            <Logo size={24} />
          </Link>
          <div className="topbar-tools">
            {user && <UserMenu email={user.email} variant={variant} />}
          </div>
        </header>
        <main id="main" className="content">
          {children}
        </main>
      </div>
    </div>
  )
}

function SideLink({ item, active }: { item: NavItem; active: boolean }) {
  const { t } = useI18n()
  return (
    <Link to={item.to} className={active ? 'side-link active' : 'side-link'} aria-current={active ? 'page' : undefined}>
      <Icon name={item.icon} />
      <span>{t(item.label)}</span>
      {item.badge ? (
        <span className="side-badge" aria-label={t('nav.unread', { count: item.badge })}>
          {item.badge > 99 ? '99+' : item.badge}
        </span>
      ) : null}
    </Link>
  )
}

/** Zamyka rozwijane menu po kliknięciu poza nim i klawiszem Esc. */
function useDismiss(open: boolean, close: () => void) {
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!open) return
    const onDown = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) close()
    }
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') close()
    }
    document.addEventListener('mousedown', onDown)
    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('mousedown', onDown)
      document.removeEventListener('keydown', onKey)
    }
  }, [open, close])
  return ref
}

function UserMenu({ email, variant }: { email: string; variant: 'user' | 'admin' }) {
  const { t } = useI18n()
  const { logout } = useAuth()
  const { navigate } = useRouter()
  const [open, setOpen] = useState(false)
  const close = useCallback(() => setOpen(false), [])
  const ref = useDismiss(open, close)
  return (
    <div className="dropdown" ref={ref}>
      <button type="button" className="user-chip" aria-expanded={open} aria-haspopup="true" onClick={() => setOpen((o) => !o)}>
        <span className="user-chip-avatar" aria-hidden="true">
          <Icon name={variant === 'admin' ? 'shield' : 'user'} size={16} />
        </span>
        <span className="sr-only">{t('nav.account')}</span>
        <Icon name="chevronDown" size={15} />
      </button>
      {open && (
        <div className="dropdown-panel user-panel">
          <div className="user-panel-head">
            <span className="muted small">{variant === 'admin' ? t('nav.loggedAs') : t('nav.loggedAs')}</span>
            <span className="masked-email-text">{email}</span>
          </div>
          <div className="menu-row">
            <ThemeSwitcher />
          </div>
          <button
            type="button"
            className="menu-item"
            onClick={async () => {
              setOpen(false)
              await logout()
              navigate('/login?loggedOut=1', { replace: true })
            }}
          >
            <Icon name="logout" /> {t('nav.logout')}
          </button>
        </div>
      )}
    </div>
  )
}
