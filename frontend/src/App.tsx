// Tabela tras aplikacji i ochrona dostępu:
//   public - każdy, guest - tylko niezalogowani (logowanie, rejestracja),
//   user - zalogowany użytkownik, admin - tylko administrator.
// Konto administratora nie ma dostępu do panelu użytkownika i odwrotnie.
import type { ReactNode } from 'react'
import { homeFor, useAuth } from './auth/AuthContext'
import { AppLayout } from './components/layout/AppLayout'
import { PublicLayout } from './components/layout/PublicLayout'
import { Spinner } from './components/ui/Primitives'
import { LoginPage, RegisterPage } from './pages/public/AuthPages'
import { NotFoundPage } from './pages/public/InfoPages'
import { Navigate, matchPath, useRouter } from './router/Router'

type Access = 'public' | 'guest' | 'user'

interface RouteDef {
  path: string
  access: Access
  render: (params: Record<string, string>) => ReactNode
}

const ROUTES: RouteDef[] = [
  { path: '/', access: 'guest', render: () => <Navigate to="/login" /> },
  { path: '/login', access: 'guest', render: () => <LoginPage /> },
  { path: '/register', access: 'guest', render: () => <RegisterPage /> },

  { path: '/panel', access: 'user', render: () => <PanelStart /> },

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
      return <AppLayout variant="user">{route.render(params)}</AppLayout>
    default:
      return <PublicLayout>{route.render(params)}</PublicLayout>
  }
}

// Tymczasowy ekran startowy panelu - lista subskrypcji i pulpit są w drodze.
function PanelStart() {
  const { user } = useAuth()
  return (
    <div className="panel">
      <h1>SubMonitor</h1>
      <p className="muted">Zalogowano jako {user?.email}. Lista subskrypcji i pulpit pojawią się w kolejnych zmianach.</p>
    </div>
  )
}
