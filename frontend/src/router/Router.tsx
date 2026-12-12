// Prosty router oparty na History API - bez zewnętrznych bibliotek.
// Każdy widok ma własny adres (np. /panel/subskrypcje), więc można go
// dodać do zakładek i odświeżyć; serwer zwraca index.html dla tych ścieżek.
import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react'
import type { MouseEvent, ReactNode } from 'react'

export interface NavigateOptions {
  replace?: boolean
  keepScroll?: boolean
}

interface RouterState {
  path: string
  search: string
  navigate: (to: string, opts?: NavigateOptions) => void
  query: URLSearchParams
  /** Ustawia parametry zapytania (filtry listy) bez nowego wpisu w historii. */
  setQuery: (params: Record<string, string | undefined>) => void
}

const RouterContext = createContext<RouterState | null>(null)

function current() {
  return { path: window.location.pathname, search: window.location.search }
}

export function RouterProvider({ children }: { children: ReactNode }) {
  const [loc, setLoc] = useState(current)

  useEffect(() => {
    const onPop = () => setLoc(current())
    window.addEventListener('popstate', onPop)
    return () => window.removeEventListener('popstate', onPop)
  }, [])

  const navigate = useCallback((to: string, opts: NavigateOptions = {}) => {
    const url = new URL(to, window.location.origin)
    const target = url.pathname + url.search + url.hash
    if (target === window.location.pathname + window.location.search + window.location.hash) return
    if (opts.replace) window.history.replaceState(null, '', target)
    else window.history.pushState(null, '', target)
    setLoc(current())
    if (!opts.keepScroll) window.scrollTo(0, 0)
  }, [])

  const value = useMemo<RouterState>(() => {
    const query = new URLSearchParams(loc.search)
    return {
      ...loc,
      navigate,
      query,
      setQuery: (params) => {
        const next = new URLSearchParams(loc.search)
        for (const [k, v] of Object.entries(params)) {
          if (v === undefined || v === '') next.delete(k)
          else next.set(k, v)
        }
        const qs = next.toString()
        navigate(loc.path + (qs ? `?${qs}` : ''), { replace: true, keepScroll: true })
      },
    }
  }, [loc, navigate])

  return <RouterContext.Provider value={value}>{children}</RouterContext.Provider>
}

export function useRouter(): RouterState {
  const ctx = useContext(RouterContext)
  if (!ctx) throw new Error('useRouter musi być użyte wewnątrz RouterProvider')
  return ctx
}

/**
 * Dopasowanie ścieżki do wzorca z parametrami, np. "/panel/subscriptions/:id".
 * Zwraca parametry albo null.
 */
export function matchPath(pattern: string, path: string): Record<string, string> | null {
  const clean = (p: string) => p.replace(/\/+$/, '') || '/'
  const a = clean(pattern).split('/')
  const b = clean(path).split('/')
  if (a.length !== b.length) return null
  const params: Record<string, string> = {}
  for (let i = 0; i < a.length; i++) {
    if (a[i].startsWith(':')) {
      if (!b[i]) return null
      try {
        params[a[i].slice(1)] = decodeURIComponent(b[i])
      } catch {
        return null // niepoprawne kodowanie %xx w adresie
      }
    } else if (a[i] !== b[i]) {
      return null
    }
  }
  return params
}

interface LinkProps {
  to: string
  children: ReactNode
  className?: string
  title?: string
  'aria-current'?: 'page' | undefined
  'aria-label'?: string
  onClick?: () => void
}

/** Odnośnik wewnętrzny - zwykły <a href>, więc działa "otwórz w nowej karcie". */
export function Link({ to, children, onClick, ...rest }: LinkProps) {
  const { navigate } = useRouter()
  const handle = (e: MouseEvent<HTMLAnchorElement>) => {
    onClick?.()
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
    e.preventDefault()
    navigate(to)
  }
  return (
    <a href={to} onClick={handle} {...rest}>
      {children}
    </a>
  )
}

/** Przekierowanie wykonywane po wyrenderowaniu. */
export function Navigate({ to }: { to: string }) {
  const { navigate } = useRouter()
  useEffect(() => {
    navigate(to, { replace: true })
  }, [to, navigate])
  return null
}
