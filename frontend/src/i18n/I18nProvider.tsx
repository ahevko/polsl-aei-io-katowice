// Kontekst tłumaczeń: wybrany język, funkcja t() i formatowanie kwot/dat
// zgodne z językiem. Wybór języka jest zapamiętywany w przeglądarce,
// a u zalogowanego użytkownika także w profilu (wiadomości e-mail).
import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react'
import type { ReactNode } from 'react'
import { formatDate, formatDateTime, formatMoney, formatMonth } from '../lib/format'
import { PrefKeys, readPref, writePref } from '../lib/prefs'
import { hasKey, translate } from './core'
import type { TKey, TParams } from './core'
import { DEFAULT_LANGUAGE, LANGUAGES, detectBrowserLanguage, findLanguage } from './languages'
import type { LanguageDef } from './languages'

export interface I18n {
  lang: string
  locale: string
  languages: LanguageDef[]
  t: (key: TKey, params?: TParams) => string
  /** Tłumaczenie klucza zbudowanego dynamicznie (np. kod błędu z API); null, gdy go brak. */
  tryT: (key: string, params?: TParams) => string | null
  setLanguage: (code: string) => void
  money: (amount: number, currency: string) => string
  date: (iso: string, style?: 'short' | 'medium' | 'long') => string
  dateTime: (value: string | Date) => string
  month: (ym: string, long?: boolean) => string
  number: (n: number, digits?: number) => string
  currencyName: (code: string) => string
}

const I18nContext = createContext<I18n | null>(null)

function initialLanguage(): LanguageDef {
  return findLanguage(readPref(PrefKeys.language)) ?? detectBrowserLanguage()
}

export function I18nProvider({ children }: { children: ReactNode }) {
  const [language, setLanguageDef] = useState<LanguageDef>(initialLanguage)

  useEffect(() => {
    document.documentElement.lang = language.code
  }, [language])

  const setLanguage = useCallback((code: string) => {
    const next = findLanguage(code)
    if (!next) return
    writePref(PrefKeys.language, next.code)
    setLanguageDef(next)
  }, [])

  const value = useMemo<I18n>(() => {
    const { dict, locale } = language
    const fallback = DEFAULT_LANGUAGE.dict
    let displayNames: Intl.DisplayNames | null = null
    try {
      displayNames = new Intl.DisplayNames([locale], { type: 'currency' })
    } catch {
      displayNames = null
    }
    return {
      lang: language.code,
      locale,
      languages: LANGUAGES,
      t: (key, params) => translate(dict, fallback, locale, key, params),
      tryT: (key, params) => (hasKey(dict, key) || hasKey(fallback, key) ? translate(dict, fallback, locale, key, params) : null),
      setLanguage,
      money: (amount, currency) => formatMoney(amount, currency, locale),
      date: (iso, style) => formatDate(iso, locale, style),
      dateTime: (v) => formatDateTime(v, locale),
      month: (ym, long) => formatMonth(ym, locale, long),
      number: (n, digits = 0) => new Intl.NumberFormat(locale, { maximumFractionDigits: digits }).format(n),
      currencyName: (code) => displayNames?.of(code) ?? code,
    }
  }, [language, setLanguage])

  return <I18nContext.Provider value={value}>{children}</I18nContext.Provider>
}

export function useI18n(): I18n {
  const ctx = useContext(I18nContext)
  if (!ctx) throw new Error('useI18n musi być użyte wewnątrz I18nProvider')
  return ctx
}
