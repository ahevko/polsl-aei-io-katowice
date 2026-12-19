// AuthContext - stan sesji (zalogowany użytkownik) dostępny w całej
// aplikacji; tworzy też klientów API (wstrzykiwanie zależności przez Context).
// Token sesji jest w ciasteczku HttpOnly - JavaScript go nie widzi.
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react'
import type { ReactNode } from 'react'
import { HttpClient } from '../api/httpClient'
import {
  AccountApi,
  AdminApi,
  AnalyticsApi,
  AuthApi,
  DictionaryApi,
  NotificationApi,
  PaymentApi,
  PersonalApi,
  SubscriptionApi,
  SupportApi,
} from '../api/services'
import type { User } from '../api/types'
import { useI18n } from '../i18n/I18nProvider'

export interface Apis {
  auth: AuthApi
  account: AccountApi
  dictionary: DictionaryApi
  personal: PersonalApi
  subscriptions: SubscriptionApi
  analytics: AnalyticsApi
  payments: PaymentApi
  notifications: NotificationApi
  support: SupportApi
  admin: AdminApi
}

interface AuthState {
  user: User | null
  ready: boolean
  /** Sesja wygasła w trakcie pracy - strona logowania pokaże komunikat. */
  sessionExpired: boolean
  api: Apis
  login: (email: string, password: string, remember: boolean) => Promise<User>
  register: (email: string, password: string) => Promise<User>
  logout: () => Promise<void>
  setUser: (u: User) => void
  /** Po usunięciu konta - sesji już nie ma na serwerze. */
  forget: () => void
}

const AuthContext = createContext<AuthState | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  const { lang, setLanguage } = useI18n()
  const [user, setUserState] = useState<User | null>(null)
  const [ready, setReady] = useState(false)
  const [sessionExpired, setSessionExpired] = useState(false)
  const userRef = useRef<User | null>(null)

  const setUser = useCallback((u: User | null) => {
    userRef.current = u
    setUserState(u)
  }, [])

  const api = useMemo<Apis>(() => {
    const http = new HttpClient('/api', () => {
      if (userRef.current) setSessionExpired(true)
      setUser(null)
    })
    return {
      auth: new AuthApi(http),
      account: new AccountApi(http),
      dictionary: new DictionaryApi(http),
      personal: new PersonalApi(http),
      subscriptions: new SubscriptionApi(http),
      analytics: new AnalyticsApi(http),
      payments: new PaymentApi(http),
      notifications: new NotificationApi(http),
      support: new SupportApi(http),
      admin: new AdminApi(http),
    }
  }, [setUser])

  // Odtworzenie sesji po odświeżeniu strony (ciasteczko wysyła przeglądarka).
  useEffect(() => {
    api.auth
      .me()
      .then((u) => {
        setUser(u)
        setLanguage(u.language)
      })
      .catch(() => setUser(null))
      .finally(() => setReady(true))
  }, [api, setUser, setLanguage])

  const value: AuthState = {
    user,
    ready,
    sessionExpired,
    api,
    async login(email, password, remember) {
      const u = await api.auth.login(email, password, remember)
      setSessionExpired(false)
      setUser(u)
      setLanguage(u.language)
      return u
    },
    async register(email, password) {
      const u = await api.auth.register(email, password, lang)
      setSessionExpired(false)
      setUser(u)
      return u
    },
    async logout() {
      await api.auth.logout().catch(() => undefined)
      setSessionExpired(false)
      setUser(null)
    },
    setUser,
    forget: () => setUser(null),
  }

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

export function useAuth(): AuthState {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth musi być użyte wewnątrz AuthProvider')
  return ctx
}

/** Klienci API (skrót). */
export function useApi(): Apis {
  return useAuth().api
}

/** Strona startowa dla roli: panel użytkownika albo panel administratora. */
export function homeFor(user: User | null): string {
  if (!user) return '/'
  return user.role === 'ADMIN' ? '/admin' : '/panel'
}
