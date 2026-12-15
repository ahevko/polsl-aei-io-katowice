package domain

import (
	"time"
)

// Współdzielenie subskrypcji: właściciel dzieli koszt między uczestników
// (każdy ma konto w systemie). Udziały zapisujemy w punktach bazowych
// (1 pb = 0,01%), żeby procenty z dwoma miejscami po przecinku sumowały się
// dokładnie do 100%.

// FullShare - 100% kosztu w punktach bazowych.
const FullShare = 10_000

// MaxMembers - ilu uczestników (poza właścicielem) może mieć subskrypcja.
const MaxMembers = 10

// MemberStatus - status zaproszenia do współdzielonej subskrypcji.
type MemberStatus string

const (
	MemberPending  MemberStatus = "PENDING"  // czeka na akceptację uczestnika
	MemberAccepted MemberStatus = "ACCEPTED" // uczestnik widzi swój udział na wykresach
	MemberRejected MemberStatus = "REJECTED" // odrzucił (dalej widoczny jako uczestnik)
)

// Member - uczestnik współdzielonej subskrypcji (inny niż właściciel).
// CategoryIDs to jego własne kategorie tej subskrypcji: wpływają tylko na
// jego statystyki.
type Member struct {
	UserID      string       `json:"userId"`
	Email       string       `json:"email"` // tylko do odczytu (z konta)
	ShareBP     int          `json:"shareBp"`
	Status      MemberStatus `json:"status"`
	CanEdit     bool         `json:"canEdit"`
	CategoryIDs []string     `json:"categoryIds"`
	InvitedAt   time.Time    `json:"invitedAt"`
	RespondedAt *time.Time   `json:"respondedAt,omitempty"`
}

// SubscriptionRole - rola użytkownika względem subskrypcji.
type SubscriptionRole string

const (
	RoleNone   SubscriptionRole = ""
	RoleOwner  SubscriptionRole = "OWNER"
	RoleMember SubscriptionRole = "MEMBER"
)

// IsShared - czy subskrypcja ma uczestników.
func (s *Subscription) IsShared() bool { return len(s.Members) > 0 }

// Member zwraca wpis uczestnika (nil, jeśli użytkownik nim nie jest).
func (s *Subscription) Member(userID string) *Member {
	for i := range s.Members {
		if s.Members[i].UserID == userID {
			return &s.Members[i]
		}
	}
	return nil
}

// RoleOf - kim jest użytkownik dla tej subskrypcji.
func (s *Subscription) RoleOf(userID string) SubscriptionRole {
	switch {
	case s.UserID == userID:
		return RoleOwner
	case s.Member(userID) != nil:
		return RoleMember
	}
	return RoleNone
}

// CanEdit - edytować może właściciel albo zaakceptowany uczestnik, któremu
// właściciel dał takie uprawnienie.
func (s *Subscription) CanEdit(userID string) bool {
	if s.UserID == userID {
		return true
	}
	m := s.Member(userID)
	return m != nil && m.CanEdit && m.Status == MemberAccepted
}

// CountsFor - czy subskrypcja trafia do statystyk użytkownika (właściciel
// zawsze, uczestnik dopiero po akceptacji).
func (s *Subscription) CountsFor(userID string) bool {
	if s.UserID == userID {
		return true
	}
	m := s.Member(userID)
	return m != nil && m.Status == MemberAccepted
}

// ShareFor - udział użytkownika w kosztach (pb). Z coverOpen = true
// właściciel "pokrywa" udziały jeszcze nieprzyjęte i odrzucone (przełącznik
// na wykresach): wtedy jego udział to 100% minus udziały zaakceptowane.
func (s *Subscription) ShareFor(userID string, coverOpen bool) int {
	if s.UserID == userID {
		if !coverOpen {
			return s.OwnerShareBP
		}
		accepted := 0
		for _, m := range s.Members {
			if m.Status == MemberAccepted {
				accepted += m.ShareBP
			}
		}
		return FullShare - accepted
	}
	if m := s.Member(userID); m != nil && m.Status == MemberAccepted {
		return m.ShareBP
	}
	return 0
}

// OpenShareBP - suma udziałów nieprzyjętych (oczekujących i odrzuconych).
func (s *Subscription) OpenShareBP() int {
	n := 0
	for _, m := range s.Members {
		if m.Status != MemberAccepted {
			n += m.ShareBP
		}
	}
	return n
}

// PriceFor - część ceny jednej płatności przypadająca na użytkownika.
func (s *Subscription) PriceFor(userID string, coverOpen bool) Money {
	return s.Price.MulRatio(int64(s.ShareFor(userID, coverOpen)), FullShare)
}

// CategoriesFor - kategorie subskrypcji z punktu widzenia użytkownika.
func (s *Subscription) CategoriesFor(userID string) []string {
	if m := s.Member(userID); m != nil && s.UserID != userID {
		if len(m.CategoryIDs) == 0 {
			return []string{CategoryOther}
		}
		return m.CategoryIDs
	}
	return s.CategoryIDs
}

// ShareInput - udział jednego uczestnika podany przez właściciela.
type ShareInput struct {
	UserID   string
	Email    string
	ShareBP  int
	CanEdit  bool
	Reinvite bool // ponowne zaproszenie osoby, która odrzuciła
}

// ShareChange - skutki zmiany podziału (do powiadomień).
type ShareChange struct {
	Invited      []string // nowi uczestnicy
	Removed      []string // usunięci uczestnicy
	ShareChanged []string // dotychczasowi uczestnicy ze zmienionym udziałem
	Changed      bool     // czy zmienił się podział kosztów lub skład uczestników
}

// SetShares ustawia podział kosztów. Suma udziałów właściciela i
// uczestników musi wynosić dokładnie 100%. Zmiana udziałów wymaga ponownej
// akceptacji od uczestników (z wyjątkiem odrzuconych - tych właściciel
// może zaprosić ponownie).
func (s *Subscription) SetShares(ownerShare int, members []ShareInput, now time.Time) (ShareChange, error) {
	var ch ShareChange
	if len(members) > MaxMembers {
		return ch, invalidP("members", "too_many", "za dużo uczestników", map[string]any{"max": MaxMembers})
	}
	if ownerShare < 0 || ownerShare > FullShare {
		return ch, invalid("ownerShare", "share_range", "udział musi być w zakresie 0-100%")
	}
	sum := ownerShare
	seen := map[string]bool{}
	for i, m := range members {
		field := "members." + itoa(i)
		if m.UserID == s.UserID {
			return ch, invalid(field+".email", "share_self", "nie możesz zaprosić samego siebie")
		}
		if seen[m.UserID] {
			return ch, invalid(field+".email", "share_duplicate", "ta osoba jest już na liście")
		}
		seen[m.UserID] = true
		if m.ShareBP <= 0 || m.ShareBP >= FullShare {
			return ch, invalid(field+".share", "share_range", "udział musi być większy od 0% i mniejszy od 100%")
		}
		sum += m.ShareBP
	}
	if len(members) > 0 && sum != FullShare {
		return ch, invalidP("ownerShare", "share_sum", "udziały muszą sumować się do 100%", map[string]any{"sum": float64(sum) / 100})
	}
	if len(members) == 0 {
		ownerShare = FullShare
	}
	ch.Changed = ownerShare != s.OwnerShareBP
	old := map[string]Member{}
	for _, m := range s.Members {
		old[m.UserID] = m
	}
	next := make([]Member, 0, len(members))
	for _, in := range members {
		prev, ok := old[in.UserID]
		if !ok {
			next = append(next, Member{UserID: in.UserID, Email: in.Email, ShareBP: in.ShareBP, Status: MemberPending,
				CanEdit: in.CanEdit, InvitedAt: now})
			ch.Invited = append(ch.Invited, in.UserID)
			ch.Changed = true
			continue
		}
		delete(old, in.UserID)
		if prev.ShareBP != in.ShareBP {
			ch.Changed = true
			ch.ShareChanged = append(ch.ShareChanged, in.UserID)
		}
		prev.ShareBP, prev.CanEdit = in.ShareBP, in.CanEdit
		if in.Reinvite && prev.Status == MemberRejected {
			prev.Status, prev.InvitedAt, prev.RespondedAt = MemberPending, now, nil
			ch.Invited = append(ch.Invited, in.UserID)
		}
		next = append(next, prev)
	}
	for id := range old {
		ch.Removed = append(ch.Removed, id)
		ch.Changed = true
	}
	s.OwnerShareBP, s.Members = ownerShare, next
	return ch, nil
}

// RequestReacceptance - po zmianie kosztów uczestnicy, którzy już
// zaakceptowali lub jeszcze nie odpowiedzieli, muszą zaakceptować subskrypcję
// ponownie. only - tylko ci uczestnicy (nil = wszyscy, np. przy zmianie ceny),
// except - osoba, która zmieniła dane, skip - świeżo zaproszeni.
func (s *Subscription) RequestReacceptance(only []string, except string, skip []string, now time.Time) []string {
	skipSet := map[string]bool{except: true}
	for _, id := range skip {
		skipSet[id] = true
	}
	onlySet := map[string]bool{}
	for _, id := range only {
		onlySet[id] = true
	}
	var out []string
	for i := range s.Members {
		m := &s.Members[i]
		if skipSet[m.UserID] || m.Status == MemberRejected || (only != nil && !onlySet[m.UserID]) {
			continue
		}
		m.Status, m.InvitedAt, m.RespondedAt = MemberPending, now, nil
		out = append(out, m.UserID)
	}
	return out
}

// Respond - uczestnik akceptuje lub odrzuca zaproszenie (albo później
// rezygnuje - wtedy status zmienia się na odrzucony).
func (s *Subscription) Respond(userID string, accept bool, categories []string, now time.Time) error {
	m := s.Member(userID)
	if m == nil || s.UserID == userID {
		return ErrNotFound
	}
	if accept && m.Status == MemberAccepted {
		return ErrInvalidState
	}
	if !accept && m.Status == MemberRejected {
		return ErrInvalidState
	}
	t := now
	m.RespondedAt = &t
	if accept {
		m.Status = MemberAccepted
		if len(categories) > 0 {
			m.CategoryIDs = append([]string(nil), categories...)
		}
		if len(m.CategoryIDs) == 0 {
			m.CategoryIDs = []string{CategoryOther}
		}
		return nil
	}
	m.Status = MemberRejected
	return nil
}

// CostChanged - czy zmiana danych subskrypcji wpływa na koszty uczestników.
func CostChanged(before, after *Subscription) bool {
	return before.Price != after.Price || before.Cycle != after.Cycle
}

// ParseShare zamienia procent (np. 33.33) na punkty bazowe.
func ParseShare(percent float64) int {
	return int(percent*100 + 0.5)
}

// MonthlyCostFor - koszt miesięczny przypadający na użytkownika.
func (s *Subscription) MonthlyCostFor(userID string, coverOpen bool) (Money, error) {
	m, err := s.MonthlyCost()
	return m.MulRatio(int64(s.ShareFor(userID, coverOpen)), FullShare), err
}

// YearlyCostFor - koszt roczny przypadający na użytkownika.
func (s *Subscription) YearlyCostFor(userID string, coverOpen bool) (Money, error) {
	m, err := s.YearlyCost()
	return m.MulRatio(int64(s.ShareFor(userID, coverOpen)), FullShare), err
}
