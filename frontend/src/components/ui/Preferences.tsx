// Preferencje wyglądu: motyw (jasny / ciemny / systemowy) i tryb prywatny
// (ukrywa kwoty na ekranie, np. w pociągu albo przy udostępnianiu ekranu).
import { createContext, useCallback, useContext, useEffect, useState } from 'react'
import type { ReactNode } from 'react'
import { PrefKeys, readPref, writePref } from '../../lib/prefs'

export type Theme = 'light' | 'dark' | 'system'

interface Preferences {
  theme: Theme
  setTheme: (t: Theme) => void
  privacy: boolean
  togglePrivacy: () => void
}

const PreferencesContext = createContext<Preferences | null>(null)

function systemDark(): boolean {
  return typeof window !== 'undefined' && window.matchMedia?.('(prefers-color-scheme: dark)').matches
}

export function PreferencesProvider({ children }: { children: ReactNode }) {
  const [theme, setThemeState] = useState<Theme>(() => {
    const saved = readPref(PrefKeys.theme)
    return saved === 'light' || saved === 'dark' ? saved : 'system'
  })
  const [privacy, setPrivacy] = useState(() => readPref(PrefKeys.privacy) === '1')

  useEffect(() => {
    const apply = () => {
      const dark = theme === 'dark' || (theme === 'system' && systemDark())
      document.documentElement.dataset.theme = dark ? 'dark' : 'light'
      document.querySelector('meta[name="theme-color"]')?.setAttribute('content', dark ? '#121417' : '#f6f7f9')
    }
    apply()
    const mq = window.matchMedia?.('(prefers-color-scheme: dark)')
    mq?.addEventListener('change', apply)
    return () => mq?.removeEventListener('change', apply)
  }, [theme])

  useEffect(() => {
    document.documentElement.classList.toggle('privacy-on', privacy)
  }, [privacy])

  const setTheme = useCallback((t: Theme) => {
    writePref(PrefKeys.theme, t === 'system' ? null : t)
    setThemeState(t)
  }, [])

  const togglePrivacy = useCallback(() => {
    setPrivacy((p) => {
      writePref(PrefKeys.privacy, p ? null : '1')
      return !p
    })
  }, [])

  return <PreferencesContext.Provider value={{ theme, setTheme, privacy, togglePrivacy }}>{children}</PreferencesContext.Provider>
}

export function usePreferences(): Preferences {
  const ctx = useContext(PreferencesContext)
  if (!ctx) throw new Error('usePreferences musi być użyte wewnątrz PreferencesProvider')
  return ctx
}
