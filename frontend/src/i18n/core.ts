// Rdzeń tłumaczeń: typy kluczy, wybór formy liczby mnogiej i podstawianie
// parametrów. Bez Reacta - testowane jednostkowo (tests/i18n.test.ts).
import type pl from './locales/pl'

/** Formy liczby mnogiej wg Intl.PluralRules (polski używa one/few/many). */
export interface PluralForms {
  one: string
  few: string
  many: string
  other: string
}

/** Kształt słownika - każdy język musi mieć te same klucze co polski. */
export type Dictionary = typeof pl

type Leaf = string | PluralForms

/** Wszystkie klucze słownika w zapisie z kropkami, np. "nav.dashboard". */
export type TKey<T = Dictionary> = {
  [K in keyof T & string]: T[K] extends Leaf ? K : `${K}.${TKey<T[K]>}`
}[keyof T & string]

export type TParams = Record<string, string | number>

function lookup(dict: unknown, key: string): Leaf | undefined {
  let cur: unknown = dict
  for (const part of key.split('.')) {
    if (cur === null || typeof cur !== 'object') return undefined
    cur = (cur as Record<string, unknown>)[part]
  }
  return typeof cur === 'string' || (cur !== null && typeof cur === 'object' && 'other' in (cur as object)) ? (cur as Leaf) : undefined
}

/** Zwraca tekst dla klucza; "{name}" zastępuje parametrami, "count" wybiera formę liczby. */
export function translate(dict: unknown, fallback: unknown, locale: string, key: string, params?: TParams): string {
  let entry = lookup(dict, key) ?? lookup(fallback, key)
  if (entry === undefined) return key
  if (typeof entry !== 'string') {
    const count = Number(params?.count ?? 0)
    const form = new Intl.PluralRules(locale).select(count) as keyof PluralForms
    entry = entry[form] ?? entry.other
  }
  if (!params) return entry
  return entry.replace(/\{(\w+)\}/g, (m, name: string) => (name in params ? String(params[name]) : m))
}

/** Czy klucz istnieje (np. tłumaczenie kodu błędu z API). */
export function hasKey(dict: unknown, key: string): boolean {
  return lookup(dict, key) !== undefined
}
