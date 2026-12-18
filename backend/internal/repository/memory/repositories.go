package memory

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
)

// Sprawdzenie w czasie kompilacji, że typy spełniają kontrakty repozytoriów.
var (
	_ repository.UserRepository         = (*UserRepository)(nil)
	_ repository.SubscriptionRepository = (*SubscriptionRepository)(nil)
	_ repository.CategoryRepository     = (*CategoryRepository)(nil)
	_ repository.PaymentRepository      = (*PaymentRepository)(nil)
	_ repository.NotificationRepository = (*NotificationRepository)(nil)
	_ repository.CurrencyRepository     = (*CurrencyRepository)(nil)
	_ repository.SessionRepository      = (*SessionRepository)(nil)
	_ repository.TicketRepository       = (*TicketRepository)(nil)
	_ repository.EventRepository        = (*EventRepository)(nil)
)

// --- użytkownicy ---------------------------------------------------------------

type UserRepository struct{ s *Store }

func (r *UserRepository) Add(_ context.Context, u *domain.User) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for _, x := range r.s.users {
		if x.Email == u.Email {
			return domain.ErrConflict
		}
	}
	r.s.users[u.ID] = *cloneUser(*u)
	return nil
}

func (r *UserRepository) GetByID(_ context.Context, id string) (*domain.User, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	u, ok := r.s.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return cloneUser(u), nil
}

func (r *UserRepository) GetByEmail(_ context.Context, email string) (*domain.User, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	for _, u := range r.s.users {
		if u.Email == email {
			return cloneUser(u), nil
		}
	}
	return nil, domain.ErrNotFound
}

func (r *UserRepository) Update(_ context.Context, u *domain.User) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if _, ok := r.s.users[u.ID]; !ok {
		return domain.ErrNotFound
	}
	r.s.users[u.ID] = *cloneUser(*u)
	return nil
}

func (r *UserRepository) Delete(_ context.Context, id string) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if _, ok := r.s.users[id]; !ok {
		return domain.ErrNotFound
	}
	delete(r.s.users, id)
	// jak ON DELETE CASCADE w bazie: typy, własne kategorie i udział
	// w cudzych subskrypcjach znikają razem z kontem
	for tid, t := range r.s.planTypes {
		if t.UserID == id {
			delete(r.s.planTypes, tid)
		}
	}
	for cid, c := range r.s.categories {
		if c.OwnerID == id {
			delete(r.s.categories, cid)
		}
	}
	for sid, stored := range r.s.subscriptions {
		if stored.Member(id) == nil {
			continue
		}
		sub := cloneSub(stored)
		kept := sub.Members[:0]
		for _, m := range sub.Members {
			if m.UserID != id {
				kept = append(kept, m)
			}
		}
		sub.Members = kept
		r.s.subscriptions[sid] = *sub
	}
	return nil
}

func (r *UserRepository) List(_ context.Context, q repository.UserQuery) ([]*domain.User, int, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	search := strings.ToLower(q.Search)
	var all []*domain.User
	for _, u := range r.s.users {
		if q.Role != "" && u.Role != q.Role {
			continue
		}
		if search != "" && !strings.Contains(u.Email, search) {
			continue
		}
		all = append(all, cloneUser(u))
	}
	sort.Slice(all, func(i, j int) bool { return all[i].CreatedAt.After(all[j].CreatedAt) })
	total := len(all)
	if q.Offset > len(all) {
		q.Offset = len(all)
	}
	all = all[q.Offset:]
	if q.Limit > 0 && len(all) > q.Limit {
		all = all[:q.Limit]
	}
	return all, total, nil
}

func (r *UserRepository) Count(_ context.Context, role domain.Role) (int, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	n := 0
	for _, u := range r.s.users {
		if role == "" || u.Role == role {
			n++
		}
	}
	return n, nil
}

// --- subskrypcje ---------------------------------------------------------------

type SubscriptionRepository struct{ s *Store }

func (r *SubscriptionRepository) Add(_ context.Context, sub *domain.Subscription) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	r.s.subscriptions[sub.ID] = *cloneSub(*sub)
	return nil
}

func (r *SubscriptionRepository) GetByID(_ context.Context, id string) (*domain.Subscription, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	sub, ok := r.s.subscriptions[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return r.s.withRefs(cloneSub(sub)), nil
}

func (r *SubscriptionRepository) filter(keep func(domain.Subscription) bool) []*domain.Subscription {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	var out []*domain.Subscription
	for _, sub := range r.s.subscriptions {
		if keep(sub) {
			out = append(out, r.s.withRefs(cloneSub(sub)))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].NextPaymentDate.Equal(out[j].NextPaymentDate) {
			return out[i].NextPaymentDate.Before(out[j].NextPaymentDate)
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func (r *SubscriptionRepository) ListByUser(_ context.Context, userID string) ([]*domain.Subscription, error) {
	return r.filter(func(s domain.Subscription) bool { return s.RoleOf(userID) != domain.RoleNone }), nil
}

func (r *SubscriptionRepository) ListActive(_ context.Context) ([]*domain.Subscription, error) {
	return r.filter(func(s domain.Subscription) bool { return s.IsActive() }), nil
}

func (r *SubscriptionRepository) ListDue(_ context.Context, day time.Time) ([]*domain.Subscription, error) {
	return r.filter(func(s domain.Subscription) bool { return s.IsDue(day) }), nil
}

func (r *SubscriptionRepository) Update(_ context.Context, sub *domain.Subscription) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if _, ok := r.s.subscriptions[sub.ID]; !ok {
		return domain.ErrNotFound
	}
	r.s.subscriptions[sub.ID] = *cloneSub(*sub)
	return nil
}

func (r *SubscriptionRepository) Delete(_ context.Context, id string) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if _, ok := r.s.subscriptions[id]; !ok {
		return domain.ErrNotFound
	}
	delete(r.s.subscriptions, id)
	return nil
}

func (r *SubscriptionRepository) DeleteByUser(_ context.Context, userID string) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for id, sub := range r.s.subscriptions {
		if sub.UserID == userID {
			delete(r.s.subscriptions, id)
		}
	}
	return nil
}

func (r *SubscriptionRepository) CountByUser(_ context.Context, userID string) (int, error) {
	return len(r.filter(func(s domain.Subscription) bool { return s.UserID == userID })), nil
}

func (r *SubscriptionRepository) Count(_ context.Context) (int, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	return len(r.s.subscriptions), nil
}

func (r *SubscriptionRepository) CountByCategory(_ context.Context, categoryID string) (int, error) {
	n := 0
	for _, s := range r.filter(func(domain.Subscription) bool { return true }) {
		n += countCat(s.CategoryIDs, categoryID)
		for _, m := range s.Members {
			n += countCat(m.CategoryIDs, categoryID)
		}
	}
	return n, nil
}

func countCat(cats []string, id string) int {
	for _, c := range cats {
		if c == id {
			return 1
		}
	}
	return 0
}

// replaceCat usuwa kategorię from i dopisuje to (bez duplikatów).
func replaceCat(cats []string, from, to string) ([]string, bool) {
	if countCat(cats, from) == 0 {
		return cats, false
	}
	var out []string
	for _, c := range cats {
		if c != from && c != to {
			out = append(out, c)
		}
	}
	return append(out, to), true
}

func (r *SubscriptionRepository) ReassignCategory(_ context.Context, from, to string) (int, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	n := 0
	for id, stored := range r.s.subscriptions {
		sub := cloneSub(stored)
		var changed bool
		if sub.CategoryIDs, changed = replaceCat(sub.CategoryIDs, from, to); changed {
			n++
		}
		for i := range sub.Members {
			var ch bool
			if sub.Members[i].CategoryIDs, ch = replaceCat(sub.Members[i].CategoryIDs, from, to); ch {
				n++
				changed = true
			}
		}
		if changed {
			r.s.subscriptions[id] = *sub
		}
	}
	return n, nil
}

// --- kategorie -----------------------------------------------------------------

type CategoryRepository struct{ s *Store }

func (r *CategoryRepository) List(_ context.Context, ownerID string) ([]domain.Category, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	out := make([]domain.Category, 0, len(r.s.categories))
	for _, c := range r.s.categories {
		if c.OwnerID == "" || c.OwnerID == ownerID {
			out = append(out, cloneCategory(c))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsCustom() != out[j].IsCustom() {
			return !out[i].IsCustom()
		}
		if out[i].Position != out[j].Position {
			return out[i].Position < out[j].Position
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func (r *CategoryRepository) Get(_ context.Context, id string) (domain.Category, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	c, ok := r.s.categories[id]
	if !ok {
		return domain.Category{}, domain.ErrNotFound
	}
	return cloneCategory(c), nil
}

func (r *CategoryRepository) Add(_ context.Context, c domain.Category) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if _, ok := r.s.categories[c.ID]; ok {
		return domain.ErrConflict
	}
	r.s.categories[c.ID] = cloneCategory(c)
	return nil
}

func (r *CategoryRepository) Update(_ context.Context, c domain.Category) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if _, ok := r.s.categories[c.ID]; !ok {
		return domain.ErrNotFound
	}
	r.s.categories[c.ID] = cloneCategory(c)
	return nil
}

func (r *CategoryRepository) Delete(_ context.Context, id string) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if _, ok := r.s.categories[id]; !ok {
		return domain.ErrNotFound
	}
	delete(r.s.categories, id)
	return nil
}

func (r *CategoryRepository) ExistAll(_ context.Context, ownerID string, ids []string) (bool, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	for _, id := range ids {
		if c, ok := r.s.categories[id]; !ok || !c.VisibleTo(ownerID) {
			return false, nil
		}
	}
	return true, nil
}

func (r *CategoryRepository) CountByOwner(_ context.Context, ownerID string) (int, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	n := 0
	for _, c := range r.s.categories {
		if c.OwnerID == ownerID && ownerID != "" {
			n++
		}
	}
	return n, nil
}

// --- płatności -----------------------------------------------------------------

type PaymentRepository struct{ s *Store }

func (r *PaymentRepository) Add(_ context.Context, p *domain.Payment) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	r.s.payments[p.ID] = *p
	return nil
}

func (r *PaymentRepository) ListByUser(_ context.Context, userID string, q repository.PaymentQuery) ([]*domain.Payment, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	var out []*domain.Payment
	for _, p := range r.s.payments {
		if p.UserID != userID || (q.SubscriptionID != "" && p.SubscriptionID != q.SubscriptionID) {
			continue
		}
		if (!q.From.IsZero() && p.Date.Before(q.From)) || (!q.To.IsZero() && p.Date.After(q.To)) {
			continue
		}
		cp := p
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Date.Equal(out[j].Date) {
			return out[i].Date.After(out[j].Date)
		}
		return out[i].SubscriptionName < out[j].SubscriptionName
	})
	return out, nil
}

func (r *PaymentRepository) GetByID(_ context.Context, id string) (*domain.Payment, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	p, ok := r.s.payments[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return &p, nil
}

func (r *PaymentRepository) Update(_ context.Context, p *domain.Payment) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if _, ok := r.s.payments[p.ID]; !ok {
		return domain.ErrNotFound
	}
	r.s.payments[p.ID] = *p
	return nil
}

func (r *PaymentRepository) Delete(_ context.Context, id string) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if _, ok := r.s.payments[id]; !ok {
		return domain.ErrNotFound
	}
	delete(r.s.payments, id)
	return nil
}

func (r *PaymentRepository) Exists(_ context.Context, subscriptionID string, date time.Time) (bool, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	for _, p := range r.s.payments {
		if p.SubscriptionID == subscriptionID && p.Date.Equal(domain.DateOnly(date)) {
			return true, nil
		}
	}
	return false, nil
}

func (r *PaymentRepository) deleteWhere(match func(domain.Payment) bool) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for id, p := range r.s.payments {
		if match(p) {
			delete(r.s.payments, id)
		}
	}
}

func (r *PaymentRepository) DeleteBySubscription(_ context.Context, subscriptionID string) error {
	r.deleteWhere(func(p domain.Payment) bool { return p.SubscriptionID == subscriptionID })
	return nil
}

func (r *PaymentRepository) DeleteByUser(_ context.Context, userID string) error {
	r.deleteWhere(func(p domain.Payment) bool { return p.UserID == userID })
	return nil
}

func (r *PaymentRepository) Count(_ context.Context) (int, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	return len(r.s.payments), nil
}

// --- powiadomienia -------------------------------------------------------------

type NotificationRepository struct{ s *Store }

func (r *NotificationRepository) Add(_ context.Context, n *domain.Notification) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if n.DedupeKey != "" {
		for _, x := range r.s.notifications {
			if x.DedupeKey == n.DedupeKey {
				return domain.ErrConflict
			}
		}
	}
	r.s.notifications[n.ID] = *cloneNotification(*n)
	return nil
}

func (r *NotificationRepository) ExistsKey(_ context.Context, key string) (bool, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	for _, n := range r.s.notifications {
		if n.DedupeKey == key {
			return true, nil
		}
	}
	return false, nil
}

func (r *NotificationRepository) ListByUser(_ context.Context, userID string, q repository.NotificationQuery) ([]*domain.Notification, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	var out []*domain.Notification
	for _, n := range r.s.notifications {
		if n.UserID != userID || (q.Channel != "" && n.Channel != q.Channel) || (q.UnreadOnly && n.ReadAt != nil) {
			continue
		}
		out = append(out, cloneNotification(n))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SentAt.After(out[j].SentAt) })
	if q.Limit > 0 && len(out) > q.Limit {
		out = out[:q.Limit]
	}
	return out, nil
}

func (r *NotificationRepository) CountUnread(_ context.Context, userID string) (int, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	n := 0
	for _, x := range r.s.notifications {
		if x.UserID == userID && x.Channel == domain.ChannelPush && x.ReadAt == nil {
			n++
		}
	}
	return n, nil
}

func (r *NotificationRepository) MarkRead(_ context.Context, userID, id string, at time.Time) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	n, ok := r.s.notifications[id]
	if !ok || n.UserID != userID {
		return domain.ErrNotFound
	}
	if n.ReadAt == nil {
		n.ReadAt = &at
		r.s.notifications[id] = n
	}
	return nil
}

func (r *NotificationRepository) MarkAllRead(_ context.Context, userID string, at time.Time) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for id, n := range r.s.notifications {
		if n.UserID == userID && n.ReadAt == nil {
			t := at
			n.ReadAt = &t
			r.s.notifications[id] = n
		}
	}
	return nil
}

func (r *NotificationRepository) DeleteByUser(_ context.Context, userID string) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for id, n := range r.s.notifications {
		if n.UserID == userID {
			delete(r.s.notifications, id)
		}
	}
	return nil
}

// --- waluty --------------------------------------------------------------------

type CurrencyRepository struct{ s *Store }

func (r *CurrencyRepository) List(_ context.Context) ([]domain.CurrencyRate, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	out := make([]domain.CurrencyRate, 0, len(r.s.currencies))
	for _, c := range r.s.currencies {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out, nil
}

func (r *CurrencyRepository) Get(_ context.Context, code domain.Currency) (domain.CurrencyRate, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	c, ok := r.s.currencies[code]
	if !ok {
		return domain.CurrencyRate{}, domain.ErrNotFound
	}
	return c, nil
}

func (r *CurrencyRepository) Add(_ context.Context, c domain.CurrencyRate) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if _, ok := r.s.currencies[c.Code]; ok {
		return domain.ErrConflict
	}
	r.s.currencies[c.Code] = c
	return nil
}

func (r *CurrencyRepository) Update(_ context.Context, c domain.CurrencyRate) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if _, ok := r.s.currencies[c.Code]; !ok {
		return domain.ErrNotFound
	}
	r.s.currencies[c.Code] = c
	return nil
}

// --- sesje ---------------------------------------------------------------------

type SessionRepository struct{ s *Store }

func (r *SessionRepository) Add(_ context.Context, sess *domain.Session) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	r.s.sessions[sess.ID] = *sess
	return nil
}

func (r *SessionRepository) GetByTokenHash(_ context.Context, hash string) (*domain.Session, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	for _, sess := range r.s.sessions {
		if sess.TokenHash == hash {
			cp := sess
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (r *SessionRepository) ListByUser(_ context.Context, userID string) ([]*domain.Session, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	var out []*domain.Session
	for _, sess := range r.s.sessions {
		if sess.UserID == userID {
			cp := sess
			out = append(out, &cp)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastSeenAt.After(out[j].LastSeenAt) })
	return out, nil
}

func (r *SessionRepository) Touch(_ context.Context, id string, at time.Time) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	sess, ok := r.s.sessions[id]
	if !ok {
		return domain.ErrNotFound
	}
	sess.LastSeenAt = at
	r.s.sessions[id] = sess
	return nil
}

func (r *SessionRepository) Delete(_ context.Context, id string) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if _, ok := r.s.sessions[id]; !ok {
		return domain.ErrNotFound
	}
	delete(r.s.sessions, id)
	return nil
}

func (r *SessionRepository) DeleteByUser(_ context.Context, userID, exceptID string) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for id, sess := range r.s.sessions {
		if sess.UserID == userID && id != exceptID {
			delete(r.s.sessions, id)
		}
	}
	return nil
}

func (r *SessionRepository) DeleteExpired(_ context.Context, now time.Time) (int, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	n := 0
	for id, sess := range r.s.sessions {
		if sess.Expired(now) {
			delete(r.s.sessions, id)
			n++
		}
	}
	return n, nil
}

// --- zgłoszenia ----------------------------------------------------------------

type TicketRepository struct{ s *Store }

func (r *TicketRepository) Add(_ context.Context, t *domain.SupportTicket) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	r.s.tickets[t.ID] = *t
	return nil
}

func (r *TicketRepository) GetByID(_ context.Context, id string) (*domain.SupportTicket, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	t, ok := r.s.tickets[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return &t, nil
}

func (r *TicketRepository) list(match func(domain.SupportTicket) bool) []*domain.SupportTicket {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	var out []*domain.SupportTicket
	for _, id := range sortedKeys(r.s.tickets) {
		if t := r.s.tickets[id]; match(t) {
			out = append(out, &t)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (r *TicketRepository) ListByUser(_ context.Context, userID string) ([]*domain.SupportTicket, error) {
	return r.list(func(t domain.SupportTicket) bool { return t.UserID == userID }), nil
}

func (r *TicketRepository) List(_ context.Context, status domain.TicketStatus) ([]*domain.SupportTicket, error) {
	return r.list(func(t domain.SupportTicket) bool { return status == "" || t.Status == status }), nil
}

func (r *TicketRepository) Update(_ context.Context, t *domain.SupportTicket) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if _, ok := r.s.tickets[t.ID]; !ok {
		return domain.ErrNotFound
	}
	r.s.tickets[t.ID] = *t
	return nil
}

func (r *TicketRepository) CountByStatus(_ context.Context, status domain.TicketStatus) (int, error) {
	return len(r.list(func(t domain.SupportTicket) bool { return status == "" || t.Status == status })), nil
}

// --- dziennik systemowy --------------------------------------------------------

type EventRepository struct{ s *Store }

func (r *EventRepository) Add(_ context.Context, e *domain.SystemEvent) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	r.s.events = append(r.s.events, *e)
	if len(r.s.events) > 5000 {
		r.s.events = r.s.events[len(r.s.events)-5000:]
	}
	return nil
}

func (r *EventRepository) List(_ context.Context, level domain.EventLevel, limit int) ([]*domain.SystemEvent, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	var out []*domain.SystemEvent
	for i := len(r.s.events) - 1; i >= 0; i-- {
		e := r.s.events[i]
		if level != "" && e.Level != level {
			continue
		}
		out = append(out, &e)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (r *EventRepository) DeleteBefore(_ context.Context, t time.Time) (int, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	kept := r.s.events[:0]
	n := 0
	for _, e := range r.s.events {
		if e.At.Before(t) {
			n++
			continue
		}
		kept = append(kept, e)
	}
	r.s.events = kept
	return n, nil
}
