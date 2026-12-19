// Tabela tras aplikacji i ochrona dostępu:
//   public - każdy, guest - tylko niezalogowani (logowanie, rejestracja),
//   user - zalogowany użytkownik, admin - tylko administrator.
// Konto administratora nie ma dostępu do panelu użytkownika i odwrotnie.
import type { ReactNode } from 'react'
import { homeFor, useAuth } from './auth/AuthContext'
import { AppLayout } from './components/layout/AppLayout'
import { PublicLayout } from './components/layout/PublicLayout'
import { Spinner } from './components/ui/Primitives'
import { AdminCategoriesPage } from './pages/admin/AdminCategoriesPage'
import { AdminCatalogPage } from './pages/admin/AdminCatalogPage'
import { AdminCurrenciesPage } from './pages/admin/AdminCurrenciesPage'
import { AdminDashboardPage } from './pages/admin/AdminDashboardPage'
import { AdminAccountPage, AdminEmailPage, AdminLogsPage } from './pages/admin/AdminMiscPages'
import { AdminSupportPage } from './pages/admin/AdminSupportPage'
import { AdminUsersPage } from './pages/admin/AdminUsersPage'
import { AnalyticsPage } from './pages/app/AnalyticsPage'
import { CalendarPage } from './pages/app/CalendarPage'
import { DashboardPage } from './pages/app/DashboardPage'
import { HistoryPage } from './pages/app/HistoryPage'
import { NotificationsPage } from './pages/app/NotificationsPage'
import { SettingsPage } from './pages/app/SettingsPage'
import { SubscriptionDetailsPage } from './pages/app/SubscriptionDetailsPage'
import { SubscriptionEditorPage } from './pages/app/SubscriptionEditorPage'
import { SubscriptionsPage } from './pages/app/SubscriptionsPage'
import { SupportPage } from './pages/app/SupportPage'
import { LoginPage, RegisterPage, ResetPasswordPage } from './pages/public/AuthPages'
import { NotFoundPage } from './pages/public/InfoPages'
import { Navigate, matchPath, useRouter } from './router/Router'

type Access = 'public' | 'guest' | 'user' | 'admin'

interface RouteDef {
  path: string
  access: Access
  render: (params: Record<string, string>) => ReactNode
}

const ROUTES: RouteDef[] = [
  { path: '/', access: 'guest', render: () => <Navigate to="/login" /> },
  { path: '/login', access: 'guest', render: () => <LoginPage /> },
  { path: '/register', access: 'guest', render: () => <RegisterPage /> },
  { path: '/reset-password', access: 'guest', render: () => <ResetPasswordPage /> },

  { path: '/panel', access: 'user', render: () => <DashboardPage /> },
  { path: '/panel/subscriptions', access: 'user', render: () => <SubscriptionsPage /> },
  { path: '/panel/subscriptions/new', access: 'user', render: () => <SubscriptionEditorPage /> },
  { path: '/panel/subscriptions/:id', access: 'user', render: (p) => <SubscriptionDetailsPage id={p.id} /> },
  { path: '/panel/subscriptions/:id/edit', access: 'user', render: (p) => <SubscriptionEditorPage id={p.id} /> },
  { path: '/panel/calendar', access: 'user', render: () => <CalendarPage /> },
  { path: '/panel/analytics', access: 'user', render: () => <AnalyticsPage /> },
  { path: '/panel/history', access: 'user', render: () => <HistoryPage /> },
  { path: '/panel/notifications', access: 'user', render: () => <NotificationsPage /> },
  { path: '/panel/settings', access: 'user', render: () => <SettingsPage /> },
  { path: '/panel/support', access: 'user', render: () => <SupportPage /> },

  { path: '/admin', access: 'admin', render: () => <AdminDashboardPage /> },
  { path: '/admin/users', access: 'admin', render: () => <AdminUsersPage /> },
  { path: '/admin/support', access: 'admin', render: () => <AdminSupportPage /> },
  { path: '/admin/categories', access: 'admin', render: () => <AdminCategoriesPage /> },
  { path: '/admin/catalog', access: 'admin', render: () => <AdminCatalogPage /> },
  { path: '/admin/currencies', access: 'admin', render: () => <AdminCurrenciesPage /> },
  { path: '/admin/logs', access: 'admin', render: () => <AdminLogsPage /> },
  { path: '/admin/email', access: 'admin', render: () => <AdminEmailPage /> },
  { path: '/admin/account', access: 'admin', render: () => <AdminAccountPage /> },
]

export function App() {
  const { path, search } = useRouter()
  const { user, ready } = useAuth()

  let route: RouteDef | undefined
  let params: Record<string, string> = {}
  for (const r of ROUTES) {
    const m = matchPath(r.path, path)
    if (m) {
      route = r
      params = m
      break
    }
  }

  if (!route) {
    return (
      <PublicLayout narrow>
        <NotFoundPage />
      </PublicLayout>
    )
  }
  if (!ready && route.access !== 'public') {
    return <Spinner />
  }

  switch (route.access) {
    case 'guest':
      if (user) return <Navigate to={homeFor(user)} />
      return <PublicLayout narrow>{route.render(params)}</PublicLayout>
    case 'user':
      if (!user) return <Navigate to={`/login?next=${encodeURIComponent(path + search)}`} />
      if (user.role !== 'USER') return <Navigate to="/admin" />
      return <AppLayout variant="user">{route.render(params)}</AppLayout>
    case 'admin':
      if (!user) return <Navigate to={`/login?next=${encodeURIComponent(path + search)}`} />
      if (user.role !== 'ADMIN') {
        return (
          <PublicLayout narrow>
            <NotFoundPage />
          </PublicLayout>
        )
      }
      return <AppLayout variant="admin">{route.render(params)}</AppLayout>
    default:
      return <PublicLayout>{route.render(params)}</PublicLayout>
  }
}
