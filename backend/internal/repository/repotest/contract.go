// Package repotest - wspólny zestaw testów kontraktu repozytoriów. Te same
// przypadki uruchamiamy dla implementacji memory, SQLite i PostgreSQL, więc
// wszystkie zachowują się identycznie (zasada podstawienia Liskov).
package repotest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
)

var now = time.Date(2026, 12, 10, 12, 30, 0, 0, time.UTC)

func day(s string) time.Time {
	t, _ := time.Parse("2006-01-02", s)
	return t
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func seed(t *testing.T, ctx context.Context, r repository.Repositories) (*domain.User, *domain.Subscription) {
	t.Helper()
	for _, c := range domain.DefaultCategories() {
		must(t, r.Categories.Add(ctx, c))
	}
	u, _ := domain.NewUser("Ala@Example.com", "hash", "pl", now)
	must(t, r.Users.Add(ctx, u))
	price, _ := domain.NewMoney(49.99, domain.PLN)
	s, err := domain.NewSubscription(u.ID, "Netflix", price, domain.Monthly, day("2026-12-15"), []string{"streaming", "other"}, now)
	must(t, err)
	must(t, s.SetDetails("rodzinny plan", "netflix.com"))
	must(t, r.Subscriptions.Add(ctx, s))
	return u, s
}

// Run uruchamia wszystkie testy kontraktu; newRepos tworzy pustą bazę.
func Run(t *testing.T, newRepos func(t *testing.T) repository.Repositories) {
	ctx := context.Background()

	t.Run("users", func(t *testing.T) {
		r := newRepos(t)
		u, _ := seed(t, ctx, r)
		if err := r.Users.Add(ctx, &domain.User{ID: "x", Email: u.Email, Role: domain.RoleUser, Language: "pl", CreatedAt: now}); !errors.Is(err, domain.ErrConflict) {
			t.Fatalf("duplikat e-maila: %v", err)
		}
		got, err := r.Users.GetByEmail(ctx, "ala@example.com")
		must(t, err)
		if got.ID != u.ID || !got.NotifyPush || got.Language != "pl" || len(got.ReminderDays) != 2 || got.LastLoginAt != nil {
			t.Fatalf("odczyt użytkownika: %+v", got)
		}
		got.RecordLogin(now)
		must(t, got.SetBudget(30000))
		must(t, got.UpdateNotificationSettings(true, []int{7}, false, true))
		must(t, got.Block())
		must(t, r.Users.Update(ctx, got))
		again, _ := r.Users.GetByID(ctx, u.ID)
		if again.LastLoginAt == nil || !again.LastLoginAt.Equal(now) || again.BudgetMinor != 30000 || again.NotifyEmail || !again.Blocked || again.ReminderDays[0] != 7 {
			t.Fatalf("aktualizacja użytkownika: %+v", again)
		}
		admin, _ := domain.NewAdmin("root@example.com", "h", now.Add(time.Hour))
		must(t, r.Users.Add(ctx, admin))
		list, total, err := r.Users.List(ctx, repository.UserQuery{Search: "ALA", Limit: 10})
		must(t, err)
		if total != 1 || len(list) != 1 || list[0].ID != u.ID {
			t.Fatalf("wyszukiwanie: %d %v", total, list)
		}
		list, total, _ = r.Users.List(ctx, repository.UserQuery{Limit: 1})
		if total != 2 || len(list) != 1 || list[0].ID != admin.ID {
			t.Fatalf("stronicowanie (najnowsi pierwsi): %d %v", total, list)
		}
		if n, _ := r.Users.Count(ctx, domain.RoleAdmin); n != 1 {
			t.Fatalf("liczba adminów %d", n)
		}
		if _, err := r.Users.GetByID(ctx, "brak"); !errors.Is(err, domain.ErrNotFound) {
			t.Fatal("brak użytkownika powinien dać ErrNotFound")
		}
	})

	t.Run("subscriptions", func(t *testing.T) {
		r := newRepos(t)
		u, s := seed(t, ctx, r)
		got, err := r.Subscriptions.GetByID(ctx, s.ID)
		must(t, err)
		if got.Name != "Netflix" || got.Price.Minor != 4999 || !got.NextPaymentDate.Equal(day("2026-12-15")) ||
			len(got.CategoryIDs) != 2 || got.CategoryIDs[0] != "streaming" || got.URL != "https://netflix.com" || got.Notes != "rodzinny plan" {
			t.Fatalf("odczyt subskrypcji: %+v", got)
		}
		due, _ := r.Subscriptions.ListDue(ctx, day("2026-12-15"))
		notDue, _ := r.Subscriptions.ListDue(ctx, day("2026-12-14"))
		if len(due) != 1 || len(notDue) != 0 {
			t.Fatalf("ListDue: %d %d", len(due), len(notDue))
		}
		must(t, got.Pause())
		got.CategoryIDs = []string{"cloud"}
		must(t, r.Subscriptions.Update(ctx, got))
		if act, _ := r.Subscriptions.ListActive(ctx); len(act) != 0 {
			t.Fatal("wstrzymana nie jest aktywna")
		}
		if n, _ := r.Subscriptions.CountByCategory(ctx, "cloud"); n != 1 {
			t.Fatalf("CountByCategory %d", n)
		}
		n, err := r.Subscriptions.ReassignCategory(ctx, "cloud", "other")
		must(t, err)
		again, _ := r.Subscriptions.GetByID(ctx, s.ID)
		if n != 1 || len(again.CategoryIDs) != 1 || again.CategoryIDs[0] != "other" {
			t.Fatalf("ReassignCategory: %d %v", n, again.CategoryIDs)
		}
		if c, _ := r.Subscriptions.CountByUser(ctx, u.ID); c != 1 {
			t.Fatalf("CountByUser %d", c)
		}
		must(t, r.Subscriptions.Delete(ctx, s.ID))
		if err := r.Subscriptions.Delete(ctx, s.ID); !errors.Is(err, domain.ErrNotFound) {
			t.Fatal("drugie usunięcie powinno dać ErrNotFound")
		}
	})

	t.Run("categories", func(t *testing.T) {
		r := newRepos(t)
		seed(t, ctx, r)
		cats, _ := r.Categories.List(ctx, "")
		if len(cats) != len(domain.DefaultCategories()) || cats[0].ID != "streaming" || cats[len(cats)-1].ID != "other" {
			t.Fatalf("kolejność kategorii: %v", cats)
		}
		c, err := r.Categories.Get(ctx, "music")
		must(t, err)
		if c.NameIn("en") != "Music" || c.Color == "" {
			t.Fatalf("tłumaczenia: %+v", c)
		}
		if ok, _ := r.Categories.ExistAll(ctx, "", []string{"music", "music", "cloud"}); !ok {
			t.Fatal("ExistAll z duplikatem")
		}
		if ok, _ := r.Categories.ExistAll(ctx, "", []string{"music", "nope"}); ok {
			t.Fatal("ExistAll z nieznaną kategorią")
		}
		c.Name, c.Translations = "Muzyka i podcasty", map[string]string{"en": "Music & podcasts"}
		must(t, r.Categories.Update(ctx, c))
		c, _ = r.Categories.Get(ctx, "music")
		if c.NameIn("en") != "Music & podcasts" {
			t.Fatal("aktualizacja tłumaczenia")
		}
		if err := r.Categories.Add(ctx, c); !errors.Is(err, domain.ErrConflict) {
			t.Fatal("duplikat kategorii")
		}
		must(t, r.Categories.Delete(ctx, "music"))
	})

	t.Run("payments", func(t *testing.T) {
		r := newRepos(t)
		u, s := seed(t, ctx, r)
		for _, d := range []string{"2026-10-15", "2026-11-15"} {
			must(t, r.Payments.Add(ctx, domain.NewPaymentAt(s, day(d), s.Price, domain.SourceBackfill, now)))
		}
		must(t, r.Payments.Add(ctx, domain.NewPayment(s, now)[0]))
		all, _ := r.Payments.ListByUser(ctx, u.ID, repository.PaymentQuery{})
		if len(all) != 3 || !all[0].Date.Equal(day("2026-12-15")) || all[2].Source != domain.SourceBackfill {
			t.Fatalf("lista płatności: %v", all)
		}
		part, _ := r.Payments.ListByUser(ctx, u.ID, repository.PaymentQuery{From: day("2026-11-01"), To: day("2026-11-30")})
		if len(part) != 1 {
			t.Fatalf("filtr dat: %d", len(part))
		}
		if ok, _ := r.Payments.Exists(ctx, s.ID, day("2026-11-15")); !ok {
			t.Fatal("Exists")
		}
		p := all[0]
		must(t, p.Edit(55.5, day("2026-12-14"), day("2026-12-31")))
		must(t, r.Payments.Update(ctx, p))
		p2, _ := r.Payments.GetByID(ctx, p.ID)
		if p2.Amount.Minor != 5550 || !p2.Date.Equal(day("2026-12-14")) {
			t.Fatalf("edycja płatności: %+v", p2)
		}
		must(t, r.Payments.Delete(ctx, p.ID))
		if n, _ := r.Payments.Count(ctx); n != 2 {
			t.Fatalf("Count %d", n)
		}
		must(t, r.Payments.DeleteBySubscription(ctx, s.ID))
		if n, _ := r.Payments.Count(ctx); n != 0 {
			t.Fatal("DeleteBySubscription")
		}
	})

	t.Run("notifications", func(t *testing.T) {
		r := newRepos(t)
		u, s := seed(t, ctx, r)
		pd := day("2026-12-15")
		key := domain.NotificationKey(s.ID, u.ID, pd, 3, domain.ChannelPush)
		n := &domain.Notification{ID: domain.NewID(), UserID: u.ID, SubscriptionID: s.ID, Kind: domain.KindReminder, Channel: domain.ChannelPush,
			PaymentDate: &pd, DaysBefore: 3, Title: "Netflix", Body: "za 3 dni", SentAt: now, DedupeKey: key}
		must(t, r.Notifications.Add(ctx, n))
		dup := *n
		dup.ID = domain.NewID()
		if err := r.Notifications.Add(ctx, &dup); !errors.Is(err, domain.ErrConflict) {
			t.Fatalf("duplikat przypomnienia: %v", err)
		}
		sys := &domain.Notification{ID: domain.NewID(), UserID: u.ID, Kind: domain.KindSupport, Channel: domain.ChannelPush,
			Title: "Odpowiedź", SentAt: now.Add(time.Minute)}
		must(t, r.Notifications.Add(ctx, sys))
		mail := &domain.Notification{ID: domain.NewID(), UserID: u.ID, Kind: domain.KindReminder, Channel: domain.ChannelEmail, SentAt: now}
		must(t, r.Notifications.Add(ctx, mail))
		if ok, _ := r.Notifications.ExistsKey(ctx, key); !ok {
			t.Fatal("ExistsKey")
		}
		if c, _ := r.Notifications.CountUnread(ctx, u.ID); c != 2 {
			t.Fatalf("nieprzeczytane (tylko push): %d", c)
		}
		list, _ := r.Notifications.ListByUser(ctx, u.ID, repository.NotificationQuery{Channel: domain.ChannelPush})
		if len(list) != 2 || list[0].ID != sys.ID || list[0].SubscriptionID != "" || list[1].PaymentDate == nil || !list[1].PaymentDate.Equal(pd) {
			t.Fatalf("lista powiadomień: %+v", list)
		}
		must(t, r.Notifications.MarkRead(ctx, u.ID, sys.ID, now))
		if err := r.Notifications.MarkRead(ctx, "obcy", n.ID, now); !errors.Is(err, domain.ErrNotFound) {
			t.Fatal("nie można oznaczyć cudzego powiadomienia")
		}
		unread, _ := r.Notifications.ListByUser(ctx, u.ID, repository.NotificationQuery{UnreadOnly: true, Channel: domain.ChannelPush})
		if len(unread) != 1 {
			t.Fatalf("UnreadOnly: %d", len(unread))
		}
		must(t, r.Notifications.MarkAllRead(ctx, u.ID, now))
		if c, _ := r.Notifications.CountUnread(ctx, u.ID); c != 0 {
			t.Fatal("MarkAllRead")
		}
	})

	t.Run("currencies", func(t *testing.T) {
		r := newRepos(t)
		for _, c := range domain.DefaultCurrencyRates(now) {
			must(t, r.Currencies.Add(ctx, c))
		}
		eur, err := r.Currencies.Get(ctx, domain.EUR)
		must(t, err)
		if eur.RatePLN != 4.25 || !eur.Active || !eur.UpdatedAt.Equal(now) {
			t.Fatalf("EUR: %+v", eur)
		}
		must(t, eur.SetRate(4.31, domain.RateSourceAPI, now.Add(time.Hour)))
		must(t, eur.SetActive(false))
		must(t, r.Currencies.Update(ctx, eur))
		list, _ := r.Currencies.List(ctx)
		if len(list) != 3 || list[0].Code != domain.EUR || list[0].RatePLN != 4.31 || list[0].Active || list[0].Source != domain.RateSourceAPI {
			t.Fatalf("lista walut: %+v", list)
		}
		if err := r.Currencies.Add(ctx, eur); !errors.Is(err, domain.ErrConflict) {
			t.Fatal("duplikat waluty")
		}
	})

	t.Run("sessions", func(t *testing.T) {
		r := newRepos(t)
		u, _ := seed(t, ctx, r)
		a := &domain.Session{ID: "s1", TokenHash: "h1", UserID: u.ID, CreatedAt: now, ExpiresAt: now.Add(time.Hour), LastSeenAt: now, UserAgent: "Firefox", IP: "10.0.0.x"}
		b := &domain.Session{ID: "s2", TokenHash: "h2", UserID: u.ID, CreatedAt: now, ExpiresAt: now.Add(-time.Minute), LastSeenAt: now}
		must(t, r.Sessions.Add(ctx, a))
		must(t, r.Sessions.Add(ctx, b))
		got, err := r.Sessions.GetByTokenHash(ctx, "h1")
		must(t, err)
		if got.ID != "s1" || !got.ExpiresAt.Equal(now.Add(time.Hour)) || got.UserAgent != "Firefox" {
			t.Fatalf("sesja: %+v", got)
		}
		must(t, r.Sessions.Touch(ctx, "s1", now.Add(time.Minute)))
		if n, _ := r.Sessions.DeleteExpired(ctx, now); n != 1 {
			t.Fatalf("DeleteExpired %d", n)
		}
		c := &domain.Session{ID: "s3", TokenHash: "h3", UserID: u.ID, CreatedAt: now, ExpiresAt: now.Add(time.Hour), LastSeenAt: now}
		must(t, r.Sessions.Add(ctx, c))
		must(t, r.Sessions.DeleteByUser(ctx, u.ID, "s3"))
		list, _ := r.Sessions.ListByUser(ctx, u.ID)
		if len(list) != 1 || list[0].ID != "s3" {
			t.Fatalf("DeleteByUser z wyjątkiem: %v", list)
		}
		must(t, r.Sessions.DeleteByUser(ctx, u.ID, ""))
		if _, err := r.Sessions.GetByTokenHash(ctx, "h3"); !errors.Is(err, domain.ErrNotFound) {
			t.Fatal("sesje usunięte")
		}
	})

	t.Run("tickets_and_events", func(t *testing.T) {
		r := newRepos(t)
		u, _ := seed(t, ctx, r)
		tk, err := domain.NewSupportTicket(u.ID, domain.TicketBug, "Wykres", "Wykres kołowy się nie ładuje", now)
		must(t, err)
		must(t, r.Tickets.Add(ctx, tk))
		if _, err := tk.Answer(domain.TicketResolved, "Naprawione, dzięki!", now.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		must(t, r.Tickets.Update(ctx, tk))
		got, _ := r.Tickets.GetByID(ctx, tk.ID)
		if got.Status != domain.TicketResolved || got.RepliedAt == nil || got.AdminReply == "" {
			t.Fatalf("zgłoszenie: %+v", got)
		}
		if l, _ := r.Tickets.List(ctx, domain.TicketOpen); len(l) != 0 {
			t.Fatal("filtr statusu")
		}
		if l, _ := r.Tickets.ListByUser(ctx, u.ID); len(l) != 1 {
			t.Fatal("ListByUser")
		}
		if n, _ := r.Tickets.CountByStatus(ctx, ""); n != 1 {
			t.Fatal("CountByStatus")
		}
		for i, lvl := range []domain.EventLevel{domain.LevelInfo, domain.LevelWarn, domain.LevelError} {
			must(t, r.Events.Add(ctx, &domain.SystemEvent{ID: domain.NewID(), At: now.Add(time.Duration(i) * time.Hour), Level: lvl, Kind: "test", Message: "m"}))
		}
		ev, _ := r.Events.List(ctx, "", 2)
		if len(ev) != 2 || ev[0].Level != domain.LevelError {
			t.Fatalf("dziennik: %v", ev)
		}
		if w, _ := r.Events.List(ctx, domain.LevelWarn, 10); len(w) != 1 {
			t.Fatal("filtr poziomu")
		}
		if n, _ := r.Events.DeleteBefore(ctx, now.Add(90*time.Minute)); n != 2 {
			t.Fatalf("DeleteBefore %d", n)
		}
	})

	runSharing(t, ctx, newRepos)
	runCatalog(t, ctx, newRepos)

	t.Run("delete_user_cascade", func(t *testing.T) {
		r := newRepos(t)
		u, s := seed(t, ctx, r)
		must(t, r.Payments.Add(ctx, domain.NewPayment(s, now)[0]))
		must(t, r.Notifications.DeleteByUser(ctx, u.ID))
		must(t, r.Payments.DeleteByUser(ctx, u.ID))
		must(t, r.Subscriptions.DeleteByUser(ctx, u.ID))
		must(t, r.Users.Delete(ctx, u.ID))
		if n, _ := r.Subscriptions.Count(ctx); n != 0 {
			t.Fatal("subskrypcje użytkownika usunięte")
		}
	})
}
