// Formatowanie i parsowanie wartości zależnych od języka (kwoty, daty).
// Czyste funkcje bez Reacta - testowane jednostkowo (tests/format.test.ts).

/** Kwota z walutą, np. "49,00 zł" / "PLN 49.00". */
export function formatMoney(amount: number, currency: string, locale: string): string {
  try {
    return new Intl.NumberFormat(locale, { style: 'currency', currency, currencyDisplay: 'symbol' }).format(amount)
  } catch {
    return `${formatAmount(amount, locale)} ${currency}`
  }
}

/** Liczba z dwoma miejscami po przecinku, np. "1234,50" albo "1,234.50". */
export function formatAmount(amount: number, locale: string): string {
  return new Intl.NumberFormat(locale, { minimumFractionDigits: 2, maximumFractionDigits: 2 }).format(amount)
}

/**
 * Odczytuje kwotę wpisaną przez użytkownika: "49", "49,5", "49.50",
 * "1 234,56", "1,234.56", "1.234,56". Zwraca null dla niepoprawnego tekstu.
 */
export function parseAmount(input: string): number | null {
  let s = input.replace(/[\s  ']/g, '').replace(/(zł|pln|eur|usd|€|\$)$/i, '')
  if (s === '') return null
  const comma = s.lastIndexOf(',')
  const dot = s.lastIndexOf('.')
  if (comma >= 0 && dot >= 0) {
    s = comma > dot ? s.replace(/\./g, '').replace(',', '.') : s.replace(/,/g, '')
  } else if (comma >= 0) {
    // sam przecinek to zwykle separator dziesiętny (49,99); wyjątek: kilka
    // przecinków albo dokładnie 3 cyfry po nim (1,234 = tysiąc dwieście…)
    const parts = s.split(',')
    const thousands = parts.length > 2 || (parts[1].length === 3 && parts[0] !== '0')
    s = thousands ? parts.join('') : `${parts[0]}.${parts[1]}`
  } else if (dot >= 0 && s.split('.').length > 2) {
    s = s.replace(/\./g, '') // 1.234.567
  }
  if (!/^\d+(\.\d+)?$/.test(s)) return null
  const n = Number(s)
  return Number.isFinite(n) ? Math.round(n * 100) / 100 : null
}

/** Data "RRRR-MM-DD" jako obiekt Date w strefie lokalnej (bez przesunięć UTC).
 *  Pełny znacznik czasu z API (np. invitedAt) zamieniamy na dzień w strefie lokalnej. */
export function parseISODate(iso: string): Date {
  if (iso.includes('T')) {
    const t = new Date(iso)
    return new Date(t.getFullYear(), t.getMonth(), t.getDate())
  }
  const [y, m, d] = iso.split('-').map(Number)
  return new Date(y, (m || 1) - 1, d || 1)
}

export function toISODate(d: Date): string {
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}

export function todayISO(offsetDays = 0): string {
  const d = new Date()
  d.setDate(d.getDate() + offsetDays)
  return toISODate(d)
}

/** Bieżący miesiąc przesunięty o offset, w formacie "RRRR-MM". */
export function monthISO(offset = 0, base = new Date()): string {
  const d = new Date(base.getFullYear(), base.getMonth() + offset, 1)
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`
}

export function formatDate(iso: string, locale: string, style: 'short' | 'medium' | 'long' = 'medium'): string {
  const d = parseISODate(iso)
  const opts: Intl.DateTimeFormatOptions =
    style === 'short'
      ? { day: '2-digit', month: '2-digit', year: 'numeric' }
      : style === 'long'
        ? { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' }
        : { day: 'numeric', month: 'short', year: 'numeric' }
  return new Intl.DateTimeFormat(locale, opts).format(d)
}

export function formatDateTime(value: string | Date, locale: string): string {
  const d = typeof value === 'string' ? new Date(value) : value
  return new Intl.DateTimeFormat(locale, { day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' }).format(d)
}

/** "RRRR-MM" -> "gru 2026" / "Dec 2026". */
export function formatMonth(ym: string, locale: string, long = false): string {
  const [y, m] = ym.split('-').map(Number)
  return new Intl.DateTimeFormat(locale, { month: long ? 'long' : 'short', year: 'numeric' }).format(new Date(y, m - 1, 1))
}

/** Liczba dni od dziś do daty (ujemna = w przeszłości). */
export function daysUntil(iso: string, today = new Date()): number {
  const a = new Date(today.getFullYear(), today.getMonth(), today.getDate())
  return Math.round((parseISODate(iso).getTime() - a.getTime()) / 86_400_000)
}

/**
 * Ukrywa część adresu e-mail (prywatność przy podglądaniu ekranu):
 * jan.kowalski@gmail.com -> ja**********@g****.com
 */
export function maskEmail(email: string): string {
  const at = email.lastIndexOf('@')
  if (at < 1) return '***'
  const local = email.slice(0, at)
  const domain = email.slice(at + 1)
  const dot = domain.lastIndexOf('.')
  const host = dot > 0 ? domain.slice(0, dot) : domain
  const tld = dot > 0 ? domain.slice(dot) : ''
  const keep = (s: string, n: number) => (s.length <= n ? s.slice(0, 1) + '*'.repeat(Math.max(s.length - 1, 1)) : s.slice(0, n) + '*'.repeat(s.length - n))
  return `${keep(local, 2)}@${keep(host, 1)}${tld}`
}

/** Krótki opis urządzenia z nagłówka User-Agent (lista sesji). */
export function describeUserAgent(ua: string): { browser: string; os: string } {
  const browser = /Edg\//.test(ua)
    ? 'Edge'
    : /OPR\//.test(ua)
      ? 'Opera'
      : /Firefox\//.test(ua)
        ? 'Firefox'
        : /Chrome\//.test(ua)
          ? 'Chrome'
          : /Safari\//.test(ua)
            ? 'Safari'
            : ''
  const os = /Windows/.test(ua)
    ? 'Windows'
    : /Android/.test(ua)
      ? 'Android'
      : /iPhone|iPad/.test(ua)
        ? 'iOS'
        : /Mac OS X/.test(ua)
          ? 'macOS'
          : /Linux/.test(ua)
            ? 'Linux'
            : ''
  return { browser, os }
}

/** Inicjały do awatara usługi: "YouTube Premium" -> "YP", "netflix" -> "NE". */
export function initials(name: string): string {
  const words = name.trim().split(/[\s\-_.+]+/).filter(Boolean)
  if (words.length === 0) return '?'
  if (words.length === 1) return words[0].slice(0, 2).toUpperCase()
  return (words[0][0] + words[1][0]).toUpperCase()
}

/** Stały kolor dla nazwy (ten sam serwis = ten sam kolor awatara). */
export function hashIndex(text: string, modulo: number): number {
  let h = 0
  for (const ch of text.toLowerCase()) h = (h * 31 + ch.charCodeAt(0)) >>> 0
  return h % modulo
}
