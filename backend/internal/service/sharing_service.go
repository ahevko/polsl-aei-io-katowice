package service

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/notify"
)

// Współdzielenie subskrypcji (WF-07): właściciel zaprasza osoby mające konto
// i ustala procentowy podział kosztów. Zaproszeni akceptują albo odrzucają
// subskrypcję; dopiero po akceptacji widzą ją na swoich wykresach.

// MemberInput - uczestnik w formularzu (adres e-mail konta i udział w %).
type MemberInput struct {
	Email        string
	SharePercent float64
	CanEdit      bool
	Reinvite     bool
}

// SharingInput - podział kosztów podany przez właściciela.
type SharingInput struct {
	OwnerSharePercent float64
	Members           []MemberInput
}

// applySharing zamienia adresy e-mail na konta i ustawia podział kosztów.
func (s *SubscriptionService) applySharing(ctx context.Context, sub *domain.Subscription, in *SharingInput, now time.Time) (domain.ShareChange, error) {
	members := make([]domain.ShareInput, 0, len(in.Members))
	for i, m := range in.Members {
		field := "members." + strconv.Itoa(i) + ".email"
		email := domain.NormalizeEmail(m.Email)
		if email == "" {
			return domain.ShareChange{}, domain.NewValidationError(field, "required", "podaj adres e-mail", nil)
		}
		u, err := s.users.GetByEmail(ctx, email)
		if errors.Is(err, domain.ErrNotFound) || (err == nil && (u.Role != domain.RoleUser || u.Blocked)) {
			return domain.ShareChange{}, domain.NewValidationError(field, "share_user_unknown",
				"nie ma konta z tym adresem - zaproszona osoba musi najpierw się zarejestrować", nil)
		}
		if err != nil {
			return domain.ShareChange{}, err
		}
		members = append(members, domain.ShareInput{UserID: u.ID, Email: u.Email, ShareBP: domain.ParseShare(m.SharePercent),
			CanEdit: m.CanEdit, Reinvite: m.Reinvite})
	}
	return sub.SetShares(domain.ParseShare(in.OwnerSharePercent), members, now)
}

// Respond - UC "Odpowiedz na zaproszenie": uczestnik akceptuje albo odrzuca
// subskrypcję (odrzucenie po wcześniejszej akceptacji = rezygnacja).
// Właściciel dostaje powiadomienie; odrzucający zostaje na liście.
func (s *SubscriptionService) Respond(ctx context.Context, userID, id string, accept bool, categoryIDs []string) (*domain.Subscription, error) {
	sub, err := s.Get(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if sub.UserID == userID {
		return nil, domain.ErrInvalidState
	}
	if accept {
		if err := s.checkCategories(ctx, userID, categoryIDs); err != nil {
			return nil, err
		}
	}
	if err := sub.Respond(userID, accept, categoryIDs, s.clock.Now()); err != nil {
		return nil, err
	}
	if err := s.subs.Update(ctx, sub); err != nil {
		return nil, err
	}
	ev := notify.ShareRejected
	if accept {
		ev = notify.ShareAccepted
	}
	m := sub.Member(userID)
	s.notifyUser(ctx, sub.UserID, sub, ev, m.Email, m.ShareBP)
	return sub, nil
}

// SetCategories - użytkownik zmienia swoje kategorie subskrypcji (uczestnik
// subskrypcji współdzielonej nie może edytować reszty danych).
func (s *SubscriptionService) SetCategories(ctx context.Context, userID, id string, categoryIDs []string) (*domain.Subscription, error) {
	sub, err := s.Get(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if len(categoryIDs) == 0 {
		categoryIDs = []string{domain.CategoryOther}
	}
	if err := s.checkCategories(ctx, userID, categoryIDs); err != nil {
		return nil, err
	}
	s.setCategories(sub, userID, categoryIDs)
	return sub, s.subs.Update(ctx, sub)
}

// notifySharing wysyła powiadomienia po zapisie: zaproszenia, prośby
// o ponowną akceptację i informację o usunięciu z listy uczestników.
func (s *SubscriptionService) notifySharing(ctx context.Context, actorID string, sub *domain.Subscription, ch domain.ShareChange, reaccept []string) {
	actor := s.email(ctx, actorID)
	for _, id := range ch.Invited {
		if m := sub.Member(id); m != nil {
			s.notifyUser(ctx, id, sub, notify.ShareInvited, actor, m.ShareBP)
		}
	}
	for _, id := range reaccept {
		if m := sub.Member(id); m != nil {
			s.notifyUser(ctx, id, sub, notify.ShareReaccept, actor, m.ShareBP)
		}
	}
	for _, id := range ch.Removed {
		s.notifyUser(ctx, id, sub, notify.ShareRemoved, actor, 0)
	}
}

// notifyDeleted - usunięta subskrypcja znika też u uczestników.
func (s *SubscriptionService) notifyDeleted(ctx context.Context, actorID string, sub *domain.Subscription) {
	actor := s.email(ctx, actorID)
	for _, m := range sub.Members {
		s.notifyUser(ctx, m.UserID, sub, notify.ShareDeleted, actor, m.ShareBP)
	}
}

func (s *SubscriptionService) email(ctx context.Context, userID string) string {
	if u, err := s.users.GetByID(ctx, userID); err == nil {
		return u.Email
	}
	return ""
}

// notifyUser - powiadomienie w aplikacji i e-mail (wg ustawień odbiorcy).
// Błąd wysyłki nie przerywa operacji - zapis już się udał.
func (s *SubscriptionService) notifyUser(ctx context.Context, to string, sub *domain.Subscription, ev notify.SharingEvent, who string, shareBP int) {
	if s.notifier == nil {
		return
	}
	u, err := s.users.GetByID(ctx, to)
	if err != nil {
		return
	}
	amount := ""
	if shareBP > 0 {
		if monthly, err := sub.MonthlyCost(); err == nil {
			amount = notify.FormatMoney(u.Language, monthly.MulRatio(int64(shareBP), domain.FullShare)) + monthSuffix(u.Language)
		}
	}
	title, body := notify.Sharing(u.Language, ev, notify.SharingData{Subscription: sub.Name, Who: who,
		SharePercent: float64(shareBP) / 100, Amount: amount})
	link := sub.ID
	if ev == notify.ShareDeleted || ev == notify.ShareRemoved {
		link = "" // subskrypcja nie jest już dostępna dla odbiorcy
	}
	_ = s.notifier.NotifyAbout(ctx, u, link, domain.KindSharing, title, body, true)
}

func monthSuffix(lang string) string {
	if lang == "en" {
		return " / month"
	}
	return " / miesiąc"
}
