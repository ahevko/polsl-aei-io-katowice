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
  custom: boolean // własna kategoria użytkownika
  subscriptions?: number
}

export interface PlanType {
  id: string
  name: string
  subscriptions: number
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
  typeId: string
  typeName?: string
  // widok zalogowanego użytkownika (subskrypcje współdzielone)
  role: 'OWNER' | 'MEMBER'
  canEdit: boolean
  myShare: number // procent
  myPrice: Money
  myMonthlyCost: Money
  myStatus?: MemberStatus
  shared: boolean
  ownerEmail: string
  ownerShare: number
  members: Member[]
}

export type MemberStatus = 'PENDING' | 'ACCEPTED' | 'REJECTED'

export interface Member {
  email: string
  share: number
  status: MemberStatus
  canEdit: boolean
  invitedAt: string
  respondedAt?: string
}

export interface SharingInput {
  ownerShare: number
  members: { email: string; share: number; canEdit: boolean; reinvite?: boolean }[]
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
  typeName?: string
  sharing?: SharingInput // tylko właściciel; brak = bez zmian
}

export interface SaveResult {
  subscription: Subscription
  backfilled: number
  reaccept?: number
}

// --- katalog usług ---

export interface CatalogPrice {
  amount: number
  currency: string
  updatedAt: string
}

export interface CatalogPlan {
  id: string
  name: string
  cycle: BillingCycle
  externalRef: string
  prices: CatalogPrice[]
}

export interface CatalogEntry {
  id: string
  name: string
  website: string
  categoryId: string
  color: string
  active: boolean
  updatedAt: string
  plans: CatalogPlan[]
}

export interface ReferencePrice {
  amount: number
  currency: string
  verifiedAt: string
  origin: string
  sourceUrl: string
}

export interface PriceComparison {
  entryId: string
  planId: string
  currency: string
  catalog: number | null
  reference: ReferencePrice | null
}

export interface ReferenceView {
  fetchedAt: string
  prices: PriceComparison[]
  newServices: { id: string; name: string; plans: number }[]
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
  shared: boolean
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
  openShares: Money // nieprzyjęte udziały w moich subskrypcjach współdzielonych
  pendingInvitations: number
  coverOpen: boolean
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
  total: Money // cała płatność (subskrypcja współdzielona)
  share: number // procent użytkownika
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
  kind: 'REMINDER' | 'SUPPORT' | 'SYSTEM' | 'SHARING'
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
