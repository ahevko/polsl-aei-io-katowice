// Typy DTO - odpowiadają strukturom z backend/internal/api/dto.go.

export type BillingCycle = 'WEEKLY' | 'MONTHLY' | 'YEARLY'
export type SubscriptionStatus = 'ACTIVE' | 'PAUSED'
export type Role = 'USER' | 'ADMIN'

export const CYCLES: BillingCycle[] = ['MONTHLY', 'YEARLY', 'WEEKLY']

export interface Money {
  amount: number
  currency: string
}

export interface User {
  id: string
  email: string
  baseCurrency: string
  role: Role
  language: string
  budget: number
  createdAt: string
  lastLoginAt?: string
}

export interface Category {
  id: string
  name: string
  translations: Record<string, string>
  color: string
  position: number
  protected: boolean
  subscriptions?: number
}

export interface CurrencyRate {
  code: string
  rate: number
  active: boolean
  source: 'REFERENCE' | 'MANUAL' | 'API' | string
  updatedAt: string
}

export interface Subscription {
  id: string
  name: string
  price: Money
  monthlyCost: Money
  cycle: BillingCycle
  nextPaymentDate: string // RRRR-MM-DD
  categoryIds: string[]
  status: SubscriptionStatus
  notes: string
  url: string
  createdAt: string
}

export interface SubscriptionInput {
  name: string
  amount: number
  currency: string
  cycle: BillingCycle
  nextPaymentDate: string
  categoryIds: string[]
  notes: string
  url: string
  recordPastPayments: boolean
}

export interface SaveResult {
  subscription: Subscription
  backfilled: number
}

export interface PaymentPreview {
  pastPayments: number
  firstDate?: string
  lastDate?: string
  total: Money
  nextPaymentDate: string
}

export type SortField = 'next' | 'name' | 'cost'

export interface SubscriptionQuery {
  q?: string
  category?: string
  status?: SubscriptionStatus | ''
  cycle?: BillingCycle | ''
  sort?: SortField
  order?: 'asc' | 'desc'
}

export interface CategoryCost {
  categoryId: string
  categoryName: string
  monthly: Money
}

export interface SubscriptionCost {
  subscriptionId: string
  name: string
  amount: Money
}

export interface Occurrence {
  date: string
  subscriptionId: string
  name: string
  amount: Money
  converted: Money
  categoryIds: string[]
}

export interface CostSummary {
  baseCurrency: string
  monthlyTotal: Money
  yearlyTotal: Money
  activeSubscriptions: number
  pausedSubscriptions: number
  byCategory: CategoryCost[]
  topSubscriptions: SubscriptionCost[]
  budget: Money
  upcoming: Occurrence[]
  next30Days: Money
}

export interface MonthTotal {
  month: string // RRRR-MM
  total: Money
  projected: boolean
}

export interface PeriodReport {
  from: string
  to: string
  baseCurrency: string
  months: MonthTotal[]
  byCategory: CategoryCost[]
  bySubscription: SubscriptionCost[]
  total: Money
}

export type PaymentSource = 'AUTO' | 'BACKFILL' | 'IMPORT'

export interface Payment {
  id: string
  subscriptionId: string
  subscriptionName: string
  date: string
  amount: Money
  converted: Money
  source: PaymentSource
}

export interface PaymentQuery {
  from?: string
  to?: string
  subscriptionId?: string
}

export interface ImportRow {
  line: number
  date?: string
  name: string
  amount?: Money
  subscriptionId?: string
  status: 'ok' | 'duplicate' | 'error'
  reason?: string
}

export interface ImportResult {
  rows: ImportRow[]
  imported: number
  duplicates: number
  errors: number
  dryRun: boolean
}

export interface NotificationItem {
  id: string
  kind: 'REMINDER' | 'SUPPORT' | 'SYSTEM'
  channel: 'EMAIL' | 'PUSH'
  title: string
  body: string
  sentAt: string
  read: boolean
  subscriptionId?: string
  paymentDate?: string
  daysBefore?: number
}

export interface NotificationSettings {
  enabled: boolean
  daysBefore: number[]
  email: boolean
  push: boolean
}

export interface SessionInfo {
  id: string
  createdAt: string
  lastSeenAt: string
  expiresAt: string
  userAgent: string
  ip: string
  current: boolean
}

export type TicketStatus = 'OPEN' | 'IN_PROGRESS' | 'RESOLVED'
export type TicketCategory = 'BUG' | 'QUESTION' | 'OTHER'

export interface Ticket {
  id: string
  category: TicketCategory
  subject: string
  message: string
  status: TicketStatus
  adminReply: string
  repliedAt?: string
  createdAt: string
  updatedAt: string
  userEmail?: string
}

// --- administrator ---

export interface WorkerInfo {
  lastRun?: string
  day?: string
  paymentsRecorded: number
  remindersSent: number
  ratesUpdated: number
  sessionsRemoved: number
  durationMs: number
  lastError?: string
  intervalMinutes: number
}

export interface AdminStats {
  users: number
  admins: number
  subscriptions: number
  payments: number
  openTickets: number
  inProgressTickets: number
  database: string
  databaseOk: boolean
  emailMode: 'simulator' | 'smtp' | string
  ratesSource: string
  ratesUpdatedAt?: string
  version: string
  startedAt: string
  worker: WorkerInfo
}

export interface AdminUser {
  id: string
  email: string
  role: Role
  language: string
  baseCurrency: string
  blocked: boolean
  createdAt: string
  lastLoginAt?: string
  subscriptions: number
  tickets: number
}

export interface Page<T> {
  items: T[]
  total: number
  page: number
  perPage: number
}

export interface SystemEvent {
  id: string
  at: string
  level: 'INFO' | 'WARN' | 'ERROR'
  kind: string
  message: string
  actor: string
}

export interface OutboxMessage {
  to: string
  subject: string
  body: string
  sentAt: string
}

export interface RatesRefresh {
  source: string
  effectiveDate: string
  updated: string[]
  missing: string[] | null
}
