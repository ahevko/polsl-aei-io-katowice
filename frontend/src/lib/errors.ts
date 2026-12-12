// Zamiana błędów API na komunikaty w wybranym języku. Backend zwraca kod
// przyczyny (reason) i parametry, a tłumaczenia są w errors.reasons.*.
import { ApiError } from '../api/httpClient'
import type { I18n } from '../i18n/I18nProvider'

export function errorMessage(err: unknown, i18n: Pick<I18n, 't' | 'tryT'>): string {
  if (err instanceof ApiError) {
    const params = err.params ?? {}
    if (err.reason) {
      const msg = i18n.tryT(`errors.reasons.${err.reason}`, params)
      if (msg) return msg
    }
    if (err.code) {
      const msg = i18n.tryT(`errors.codes.${err.code}`, params)
      if (msg) return msg
    }
    if (err.message && err.message !== 'error') return err.message
  }
  return i18n.t('errors.codes.internal')
}

/** Błąd konkretnego pola formularza (albo undefined). */
export function fieldError(err: unknown, field: string, i18n: Pick<I18n, 't' | 'tryT'>): string | undefined {
  if (err instanceof ApiError && err.field === field) return errorMessage(err, i18n)
  return undefined
}
