// HttpClient - jedyne miejsce, w którym frontend komunikuje się z backendem.
// Sesja jest w ciasteczku HttpOnly (przeglądarka dołącza je sama), a każde
// żądanie ma nagłówek X-Requested-With - ochrona przed atakami CSRF.

export class ApiError extends Error {
  readonly status: number
  readonly code?: string // validation, not_found, unauthorized, rate_limited…
  readonly field?: string // pole formularza, którego dotyczy błąd
  readonly reason?: string // kod przyczyny tłumaczony w errors.reasons.*
  readonly params?: Record<string, string | number>

  constructor(status: number, message: string, extra: Partial<Pick<ApiError, 'code' | 'field' | 'reason' | 'params'>> = {}) {
    super(message)
    this.status = status
    this.code = extra.code
    this.field = extra.field
    this.reason = extra.reason
    this.params = extra.params
  }

  isField(name: string): boolean {
    return this.field === name
  }
}

export class HttpClient {
  private readonly baseUrl: string
  private readonly onUnauthorized: () => void

  constructor(baseUrl: string, onUnauthorized: () => void) {
    this.baseUrl = baseUrl
    this.onUnauthorized = onUnauthorized
  }

  async request<T>(method: string, path: string, body?: unknown, raw?: BodyInit): Promise<T> {
    const headers: Record<string, string> = { 'X-Requested-With': 'SubMonitor', Accept: 'application/json' }
    if (body !== undefined) headers['Content-Type'] = 'application/json'
    let res: Response
    try {
      res = await fetch(this.baseUrl + path, {
        method,
        headers,
        credentials: 'same-origin',
        body: raw ?? (body === undefined ? undefined : JSON.stringify(body)),
      })
    } catch {
      throw new ApiError(0, 'network', { code: 'network' })
    }
    if (!res.ok) {
      const err = await res.json().catch(() => ({ error: res.statusText }))
      if (res.status === 401 && !path.startsWith('/auth/')) this.onUnauthorized()
      throw new ApiError(res.status, err.error ?? 'error', {
        code: err.code ?? (res.status >= 500 ? 'internal' : undefined),
        field: err.field,
        reason: err.reason,
        params: err.params,
      })
    }
    const text = await res.text() // 204/202 - pusta odpowiedź
    return (text ? JSON.parse(text) : undefined) as T
  }

  get<T>(path: string) {
    return this.request<T>('GET', path)
  }
  post<T>(path: string, body?: unknown) {
    return this.request<T>('POST', path, body)
  }
  put<T>(path: string, body?: unknown) {
    return this.request<T>('PUT', path, body)
  }
  delete<T = void>(path: string, body?: unknown) {
    return this.request<T>('DELETE', path, body)
  }
  upload<T>(path: string, file: File) {
    const form = new FormData()
    form.append('file', file)
    return this.request<T>('POST', path, undefined, form)
  }

  /** Adres do pobrania pliku (CSV, eksport danych) - ciasteczko sesji idzie samo. */
  url(path: string): string {
    return this.baseUrl + path
  }
}

/** Buduje "?a=1&b=2" z pominięciem pustych wartości. */
export function queryString(params: Record<string, string | number | undefined | null>): string {
  const q = new URLSearchParams()
  for (const [k, v] of Object.entries(params)) {
    if (v !== undefined && v !== null && v !== '') q.set(k, String(v))
  }
  const s = q.toString()
  return s ? `?${s}` : ''
}
