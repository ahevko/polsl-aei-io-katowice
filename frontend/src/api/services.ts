// Klienci zasobów REST API - odpowiadają kontrolerom (handlerom) backendu.
import { queryString } from './httpClient'
import type { HttpClient } from './httpClient'
import type {
  Category,
  CostSummary,
  CurrencyRate,
  NotificationItem,
  NotificationSettings,
  Occurrence,
  Payment,
  PaymentPreview,
  PaymentQuery,
  PeriodReport,
  PlanType,
  SaveResult,
  SessionInfo,
  Subscription,
  SubscriptionInput,
  SubscriptionQuery,
  Ticket,
  TicketCategory,
  User,
} from './types'

export class AuthApi {
  private readonly http: HttpClient
  constructor(http: HttpClient) {
    this.http = http
  }
  register(email: string, password: string, language: string) {
    return this.http.post<User>('/auth/register', { email, password, language })
  }
  login(email: string, password: string, remember: boolean) {
    return this.http.post<User>('/auth/login', { email, password, remember })
  }
  logout() {
    return this.http.post<void>('/auth/logout')
  }
  me() {
    return this.http.get<User>('/me')
  }
  requestPasswordReset(email: string) {
    return this.http.post<void>('/auth/password-reset/request', { email })
  }
  confirmPasswordReset(email: string, code: string, newPassword: string) {
    return this.http.post<void>('/auth/password-reset/confirm', { email, code, newPassword })
  }
}

export class AccountApi {
  private readonly http: HttpClient
  constructor(http: HttpClient) {
    this.http = http
  }
  updateSettings(settings: { baseCurrency?: string; language?: string; budget?: number }) {
    return this.http.put<User>('/me/settings', settings)
  }
  changePassword(currentPassword: string, newPassword: string) {
    return this.http.put<void>('/me/password', { currentPassword, newPassword })
  }
  deleteAccount(password: string) {
    return this.http.delete('/me', { password })
  }
  notificationSettings() {
    return this.http.get<NotificationSettings>('/me/notifications')
  }
  updateNotificationSettings(settings: NotificationSettings) {
    return this.http.put<NotificationSettings>('/me/notifications', settings)
  }
  sessions() {
    return this.http.get<SessionInfo[]>('/me/sessions')
  }
  revokeSession(id: string) {
    return this.http.delete(`/me/sessions/${encodeURIComponent(id)}`)
  }
  revokeOtherSessions() {
    return this.http.post<void>('/me/sessions/revoke-others')
  }
  exportUrl() {
    return this.http.url('/me/export')
  }
}

export class DictionaryApi {
  private readonly http: HttpClient
  constructor(http: HttpClient) {
    this.http = http
  }
  categories() {
    return this.http.get<Category[]>('/categories')
  }
  currencies() {
    return this.http.get<CurrencyRate[]>('/currencies')
  }
}

export class SubscriptionApi {
  private readonly http: HttpClient
  constructor(http: HttpClient) {
    this.http = http
  }
  // filtrowanie i sortowanie po stronie serwera
  list(query: SubscriptionQuery = {}) {
    return this.http.get<Subscription[]>('/subscriptions' + queryString({ ...query }))
  }
  get(id: string) {
    return this.http.get<Subscription>(`/subscriptions/${encodeURIComponent(id)}`)
  }
  create(input: SubscriptionInput) {
    return this.http.post<SaveResult>('/subscriptions', input)
  }
  preview(input: SubscriptionInput) {
    return this.http.post<PaymentPreview>('/subscriptions/preview', input)
  }
  update(id: string, input: SubscriptionInput) {
    return this.http.put<SaveResult>(`/subscriptions/${encodeURIComponent(id)}`, input)
  }
  remove(id: string) {
    return this.http.delete(`/subscriptions/${encodeURIComponent(id)}`)
  }
  pause(id: string) {
    return this.http.post<Subscription>(`/subscriptions/${encodeURIComponent(id)}/pause`)
  }
  resume(id: string, nextPaymentDate: string) {
    return this.http.post<Subscription>(`/subscriptions/${encodeURIComponent(id)}/resume`, { nextPaymentDate })
  }
  /** Odpowiedź na zaproszenie do subskrypcji współdzielonej (albo rezygnacja). */
  respond(id: string, accept: boolean, categoryIds: string[] = []) {
    return this.http.post<Subscription>(`/subscriptions/${encodeURIComponent(id)}/respond`, { accept, categoryIds })
  }
  /** Własne kategorie subskrypcji (np. uczestnika subskrypcji współdzielonej). */
  setCategories(id: string, categoryIds: string[]) {
    return this.http.put<Subscription>(`/subscriptions/${encodeURIComponent(id)}/categories`, { categoryIds })
  }
}

/** Własne kategorie i typy subskrypcji użytkownika. */
export class PersonalApi {
  private readonly http: HttpClient
  constructor(http: HttpClient) {
    this.http = http
  }
  createCategory(name: string, color: string) {
    return this.http.post<Category>('/categories', { name, color })
  }
  updateCategory(id: string, name: string, color: string) {
    return this.http.put<Category>(`/categories/${encodeURIComponent(id)}`, { name, color })
  }
  deleteCategory(id: string) {
    return this.http.delete<{ moved: number }>(`/categories/${encodeURIComponent(id)}`)
  }
  types() {
    return this.http.get<PlanType[]>('/plan-types')
  }
  createType(name: string) {
    return this.http.post<PlanType>('/plan-types', { name })
  }
  renameType(id: string, name: string) {
    return this.http.put<PlanType>(`/plan-types/${encodeURIComponent(id)}`, { name })
  }
  deleteType(id: string) {
    return this.http.delete(`/plan-types/${encodeURIComponent(id)}`)
  }
}

export class AnalyticsApi {
  private readonly http: HttpClient
  constructor(http: HttpClient) {
    this.http = http
  }
  // cover = true: właściciel liczy jako swoje udziały nieprzyjęte przez uczestników
  summary(cover = false) {
    return this.http.get<CostSummary>('/analytics/summary' + queryString({ cover: cover ? 1 : undefined }))
  }
  report(from: string, to: string, cover = false) {
    return this.http.get<PeriodReport>('/analytics/report' + queryString({ from, to, cover: cover ? 1 : undefined }))
  }
  calendar(from: string, to: string, cover = false) {
    return this.http.get<{ baseCurrency: string; payments: Occurrence[] }>(
      '/analytics/calendar' + queryString({ from, to, cover: cover ? 1 : undefined }),
    )
  }
}

export class PaymentApi {
  private readonly http: HttpClient
  constructor(http: HttpClient) {
    this.http = http
  }
  list(query: PaymentQuery = {}) {
    return this.http.get<Payment[]>('/payments' + queryString({ ...query }))
  }
  update(id: string, amount: number, date: string) {
    return this.http.put<Payment>(`/payments/${encodeURIComponent(id)}`, { amount, date })
  }
  remove(id: string) {
    return this.http.delete(`/payments/${encodeURIComponent(id)}`)
  }
  exportUrl(query: PaymentQuery = {}) {
    return this.http.url('/payments/export.csv' + queryString({ ...query }))
  }
}

export class NotificationApi {
  private readonly http: HttpClient
  constructor(http: HttpClient) {
    this.http = http
  }
  list(opts: { unread?: boolean; channel?: 'EMAIL' | 'PUSH' | ''; limit?: number } = {}) {
    return this.http.get<{ items: NotificationItem[]; unread: number }>(
      '/notifications' + queryString({ unread: opts.unread ? 1 : undefined, channel: opts.channel, limit: opts.limit }),
    )
  }
  unreadCount() {
    return this.http.get<{ unread: number }>('/notifications/unread-count')
  }
  markRead(id: string) {
    return this.http.post<void>(`/notifications/${encodeURIComponent(id)}/read`)
  }
  markAllRead() {
    return this.http.post<void>('/notifications/read-all')
  }
}

export class SupportApi {
  private readonly http: HttpClient
  constructor(http: HttpClient) {
    this.http = http
  }
  mine() {
    return this.http.get<Ticket[]>('/support/tickets')
  }
  create(category: TicketCategory, subject: string, message: string) {
    return this.http.post<Ticket>('/support/tickets', { category, subject, message })
  }
}

export interface CategoryPayload {
  name: string
  translations: Record<string, string>
  color: string
  position?: number
}

