// Słowniki (kategorie, waluty) - pobierane raz i współdzielone przez widoki.
import { useCallback, useEffect, useState } from 'react'
import type { Category, CurrencyRate } from '../api/types'
import { useAuth } from '../auth/AuthContext'
import { usePreferences } from '../components/ui/Preferences'
import { useI18n } from '../i18n/I18nProvider'

interface Dictionaries {
  categories: Category[]
  currencies: CurrencyRate[]
}

// pamięć podręczna na użytkownika - kategorie własne widzi tylko ich autor
let cache: { at: number; user: string; promise: Promise<Dictionaries> } | null = null
const TTL = 5 * 60_000

/** Wymusza ponowne pobranie słowników (np. po zmianach administratora). */
export function invalidateDictionaries() {
  cache = null
}

// Paleta kategorialna (jasny -> ciemny motyw) - te same odcienie,
// dobrane pod kątem rozróżnialności także przy zaburzeniach widzenia barw.
export const CATEGORY_PALETTE: { light: string; dark: string }[] = [
  { light: '#2A78D6', dark: '#3987E5' },
  { light: '#EB6834', dark: '#D95926' },
  { light: '#1BAF7A', dark: '#199E70' },
  { light: '#EDA100', dark: '#C98500' },
  { light: '#E87BA4', dark: '#D55181' },
  { light: '#008300', dark: '#0CA30C' },
  { light: '#6250D6', dark: '#9085E9' },
  { light: '#E34948', dark: '#E66767' },
  { light: '#8A8FA3', dark: '#8B90A8' },
]

/** Wariant koloru kategorii dla ciemnego motywu. */
export function themedColor(hex: string, dark = document.documentElement.dataset.theme === 'dark'): string {
  if (!dark) return hex
  const entry = CATEGORY_PALETTE.find((p) => p.light.toLowerCase() === hex.toLowerCase())
  return entry ? entry.dark : hex
}

export function useDictionaries() {
  const { api, user } = useAuth()
  const userId = user?.id ?? ''
  const [version, setVersion] = useState(0)
  const { lang } = useI18n()
  const { theme } = usePreferences() // odświeżenie kolorów po zmianie motywu
  const dark = theme === 'dark' || (theme === 'system' && !!window.matchMedia?.('(prefers-color-scheme: dark)').matches)
  const [data, setData] = useState<Dictionaries>({ categories: [], currencies: [] })
  const [ready, setReady] = useState(false)

  useEffect(() => {
    if (!cache || cache.user !== userId || Date.now() - cache.at > TTL) {
      const promise = Promise.all([api.dictionary.categories(), api.dictionary.currencies()]).then(([categories, currencies]) => ({ categories, currencies }))
      cache = { at: Date.now(), user: userId, promise }
      promise.catch(() => {
        cache = null
      })
    }
    let alive = true
    cache.promise
      .then((d) => {
        if (alive) {
          setData(d)
          setReady(true)
        }
      })
      .catch(() => alive && setReady(true))
    return () => {
      alive = false
    }
  }, [api, userId, version])

  /** Pobiera słowniki ponownie (np. po dodaniu własnej kategorii). */
  const reload = useCallback(() => {
    cache = null
    setVersion((v) => v + 1)
  }, [])

  const categoryName = useCallback(
    (id: string) => {
      const c = data.categories.find((x) => x.id === id)
      return c ? c.translations[lang] || c.name : id
    },
    [data.categories, lang],
  )

  const categoryColor = useCallback(
    (id: string) => {
      const idx = data.categories.findIndex((x) => x.id === id)
      const c = data.categories[idx]
      const base = c?.color || CATEGORY_PALETTE[Math.max(idx, 0) % CATEGORY_PALETTE.length].light
      return themedColor(base, dark)
    },
    [data.categories, dark],
  )

  return { ...data, ready, categoryName, categoryColor, reload }
}
