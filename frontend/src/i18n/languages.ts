// Rejestr języków interfejsu. Na razie tylko polski - kolejny język to nowy
// plik w locales/ (typ Dictionary pilnuje kompletności) i wpis poniżej.
import type { Dictionary } from './core'
import pl from './locales/pl'

export interface LanguageDef {
  code: string // kod zapisywany w profilu użytkownika
  label: string // nazwa języka w tym języku
  locale: string // format liczb i dat (Intl)
  dict: Dictionary
}

export const LANGUAGES: LanguageDef[] = [
  { code: 'pl', label: 'Polski', locale: 'pl-PL', dict: pl },
]

export const DEFAULT_LANGUAGE = LANGUAGES[0]

export function findLanguage(code: string | null | undefined): LanguageDef | undefined {
  if (!code) return undefined
  const short = code.toLowerCase().split('-')[0]
  return LANGUAGES.find((l) => l.code === short)
}

/** Język przeglądarki, jeśli jest obsługiwany. */
export function detectBrowserLanguage(): LanguageDef {
  const list = typeof navigator !== 'undefined' ? navigator.languages ?? [navigator.language] : []
  for (const code of list) {
    const lang = findLanguage(code)
    if (lang) return lang
  }
  return DEFAULT_LANGUAGE
}
