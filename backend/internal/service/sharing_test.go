package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/pricing"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
)

// --- subskrypcje współdzielone -------------------------------------------------------

func sharing(owner float64, members ...MemberInput) *SharingInput {
	return &SharingInput{OwnerSharePercent: owner, Members: members}
}

func (f *fixture) inbox(userID string) []*domain.Notification {
	f.t.Helper()
	list, _, err := f.notifs.Inbox(f.ctx, userID, repository.NotificationQuery{Channel: domain.ChannelPush})
	f.must(err)
	return list
}

// find - powiadomienie z fragmentem tytułu (kilka powstaje w tej samej chwili).
func find(list []*domain.Notification, title string) *domain.Notification {
	for _, n := range list {
		if strings.Contains(n.Title, title) {
			return n
		}
	}
	return nil
}

func TestSharedSubscriptionFlow(t *testing.T) {
	f := newFixture(t)
	owner, ania, bartek := f.user("wlasciciel@example.com"), f.user("ania@example.com"), f.user("bartek@example.com")
	in := SubscriptionInput{Name: "Netflix Premium", Amount: 60, Currency: "PLN", Cycle: "MONTHLY", NextPaymentDate: day("2026-11-20"),
		CategoryIDs: []string{"streaming"}, TypeName: "Premium",
		Sharing: sharing(50, MemberInput{Email: "Ania@example.com", SharePercent: 30}, MemberInput{Email: "bartek@example.com", SharePercent: 20})}

	// walidacja: suma udziałów i nieistniejące konto
	bad := in
	bad.Sharing = sharing(60, MemberInput{Email: "ania@example.com", SharePercent: 30}, MemberInput{Email: "bartek@example.com", SharePercent: 20})
	if _, err := f.subs.Create(f.ctx, owner.ID, bad); reason(err) != "share_sum" {
		t.Fatalf("suma udziałów: %v", err)
	}
	bad.Sharing = sharing(50, MemberInput{Email: "nikt@example.com", SharePercent: 50})
	if _, err := f.subs.Create(f.ctx, owner.ID, bad); reason(err) != "share_user_unknown" {
		t.Fatalf("nieznane konto: %v", err)
	}
	bad.Sharing = sharing(50, MemberInput{Email: "wlasciciel@example.com", SharePercent: 50})
	if _, err := f.subs.Create(f.ctx, owner.ID, bad); reason(err) != "share_self" {
		t.Fatalf("zaproszenie samego siebie: %v", err)
	}

	res, err := f.subs.Create(f.ctx, owner.ID, in)
	f.must(err)
	sub := res.Subscription
	if sub.TypeName != "Premium" || len(sub.Members) != 2 || sub.Members[0].Status != domain.MemberPending {
		t.Fatalf("zapisana subskrypcja: %+v", sub)
	}
	if n := f.inbox(ania.ID); len(n) != 1 || n[0].Kind != domain.KindSharing || n[0].SubscriptionID != sub.ID {
		t.Fatalf("zaproszenie w skrzynce: %+v", n)
	}

	// zaproszona osoba widzi subskrypcję, ale nie ma jej na wykresach
	list, _ := f.subs.List(f.ctx, ania.ID)
	if len(list) != 1 {
		t.Fatalf("lista uczestnika: %d", len(list))
	}
	sum, _ := f.analyt.Summary(f.ctx, ania.ID, AnalyticsOptions{})
	if sum.MonthlyTotal.Minor != 0 || sum.PendingInvitations != 1 {
		t.Fatalf("podsumowanie przed akceptacją: %+v", sum)
	}
	// właściciel: domyślnie tylko swój udział, z przełącznikiem - także nieprzyjęte
	sum, _ = f.analyt.Summary(f.ctx, owner.ID, AnalyticsOptions{})
	if sum.MonthlyTotal.Minor != 3000 || sum.OpenShares.Minor != 3000 {
		t.Fatalf("właściciel - swój udział: %+v", sum)
	}
	sum, _ = f.analyt.Summary(f.ctx, owner.ID, AnalyticsOptions{CoverOpen: true})
	if sum.MonthlyTotal.Minor != 6000 {
		t.Fatalf("właściciel pokrywa resztę: %d", sum.MonthlyTotal.Minor)
	}

	// uczestnik nie może edytować bez uprawnienia
	if _, err := f.subs.Update(f.ctx, ania.ID, sub.ID, in); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("edycja bez uprawnień: %v", err)
	}
	if err := f.subs.Delete(f.ctx, ania.ID, sub.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("usunięcie przez uczestnika: %v", err)
	}

	// Ania akceptuje (z własną kategorią), Bartek odrzuca
	cat, err := f.cats.CreateOwn(f.ctx, ania.ID, CategoryInput{Name: "Wspólne z domem"})
	f.must(err)
	if _, err := f.subs.Respond(f.ctx, ania.ID, sub.ID, true, []string{cat.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.subs.Respond(f.ctx, bartek.ID, sub.ID, false, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := f.subs.Respond(f.ctx, bartek.ID, sub.ID, false, nil); !errors.Is(err, domain.ErrInvalidState) {
		t.Fatal("ponowne odrzucenie")
	}
	got, _ := f.subs.Get(f.ctx, owner.ID, sub.ID)
	if got.Members[1].Status != domain.MemberRejected || len(got.Members) != 2 {
		t.Fatal("odrzucający zostaje na liście uczestników")
	}
	ownerInbox := f.inbox(owner.ID)
	if len(ownerInbox) != 2 || find(ownerInbox, "odrzuca") == nil || find(ownerInbox, "akceptuje") == nil {
		t.Fatalf("powiadomienia właściciela: %+v", ownerInbox)
	}
	sum, _ = f.analyt.Summary(f.ctx, ania.ID, AnalyticsOptions{})
	if sum.MonthlyTotal.Minor != 1800 || len(sum.ByCategory) != 1 || sum.ByCategory[0].CategoryID != cat.ID {
		t.Fatalf("podsumowanie uczestnika: %+v", sum)
	}
	sum, _ = f.analyt.Summary(f.ctx, owner.ID, AnalyticsOptions{CoverOpen: true})
	if sum.MonthlyTotal.Minor != 4200 || sum.OpenShares.Minor != 1200 {
		t.Fatalf("właściciel po odpowiedziach: %+v", sum)
	}

	// Worker: wpis dla właściciela i zaakceptowanej uczestniczki
	f.clock.t = time.Date(2026, 11, 20, 8, 0, 0, 0, time.UTC)
	_, err = f.worker.RunOnce(f.ctx, f.clock.t)
	f.must(err)
	ap, _, _ := f.history.History(f.ctx, ania.ID, repository.PaymentQuery{})
	op, _, _ := f.history.History(f.ctx, owner.ID, repository.PaymentQuery{})
	bp, _, _ := f.history.History(f.ctx, bartek.ID, repository.PaymentQuery{})
	if len(ap) != 1 || ap[0].Payment.Amount.Minor != 1800 || ap[0].Payment.Total.Minor != 6000 || len(bp) != 0 {
		t.Fatalf("historia uczestniczki: %+v", ap)
	}
	if len(op) != 1 || op[0].Payment.Amount.Minor != 3000 || op[0].Payment.Covered.Minor != 4200 {
		t.Fatalf("historia właściciela: %+v", op[0].Payment)
	}
	rep, err := f.report.Report(f.ctx, owner.ID, AnalyticsOptions{CoverOpen: true}, day("2026-11-01"), day("2026-11-01"))
	f.must(err)
	if rep.Total.Minor != 4200 {
		t.Fatalf("raport z pokryciem: %d", rep.Total.Minor)
	}

	// zmiana podziału: ponowna akceptacja tylko osoby, której udział się zmienił
	in.Sharing = sharing(40, MemberInput{Email: "ania@example.com", SharePercent: 40}, MemberInput{Email: "bartek@example.com", SharePercent: 20, Reinvite: true})
	upd, err := f.subs.Update(f.ctx, owner.ID, sub.ID, in)
	f.must(err)
	if upd.Reaccept != 1 || upd.Subscription.Members[0].Status != domain.MemberPending || upd.Subscription.Members[1].Status != domain.MemberPending {
		t.Fatalf("po zmianie podziału: %+v %+v", upd.Reaccept, upd.Subscription.Members)
	}
	if find(f.inbox(ania.ID), "zaakceptuj ponownie") == nil {
		t.Fatal("prośba o ponowną akceptację")
	}

	// uprawnienie do edycji: uczestnik po akceptacji może zmienić cenę - wtedy
	// ponownej akceptacji potrzebują wszyscy pozostali (oprócz niego)
	in.Sharing = sharing(40, MemberInput{Email: "ania@example.com", SharePercent: 40, CanEdit: true}, MemberInput{Email: "bartek@example.com", SharePercent: 20})
	_, err = f.subs.Update(f.ctx, owner.ID, sub.ID, in)
	f.must(err)
	_, err = f.subs.Respond(f.ctx, ania.ID, sub.ID, true, nil)
	f.must(err)
	_, err = f.subs.Respond(f.ctx, bartek.ID, sub.ID, true, nil)
	f.must(err)
	edit := in
	edit.Amount, edit.Sharing, edit.CategoryIDs = 67, nil, nil
	upd, err = f.subs.Update(f.ctx, ania.ID, sub.ID, edit)
	f.must(err)
	ms := upd.Subscription.Members
	if ms[0].Status != domain.MemberAccepted || ms[1].Status != domain.MemberPending || upd.Subscription.OwnerShareBP != 4000 {
		t.Fatalf("edycja przez uczestnika: %+v", ms)
	}
	if len(ms[0].CategoryIDs) != 1 || ms[0].CategoryIDs[0] != cat.ID || upd.Subscription.CategoryIDs[0] != "streaming" {
		t.Fatal("kategorie właściciela i uczestnika są niezależne")
	}

	// usunięcie przez właściciela znika u wszystkich (z historią)
	f.must(f.subs.Delete(f.ctx, owner.ID, sub.ID))
	if l, _ := f.subs.List(f.ctx, ania.ID); len(l) != 0 {
		t.Fatal("subskrypcja u uczestnika po usunięciu")
	}
	if ap, _, _ := f.history.History(f.ctx, ania.ID, repository.PaymentQuery{}); len(ap) != 0 {
		t.Fatal("historia uczestnika po usunięciu")
	}
	if n := find(f.inbox(bartek.ID), "została usunięta"); n == nil || n.SubscriptionID != "" {
		t.Fatalf("powiadomienie o usunięciu: %+v", n)
	}
}

func TestSharedReminders(t *testing.T) {
	f := newFixture(t)
	owner, ania := f.user("wlasciciel@example.com"), f.user("ania@example.com")
	res, err := f.subs.Create(f.ctx, owner.ID, SubscriptionInput{Name: "Spotify Duo", Amount: 30.99, Currency: "PLN", Cycle: "MONTHLY",
		NextPaymentDate: day("2026-11-20"), Sharing: sharing(50, MemberInput{Email: "ania@example.com", SharePercent: 50})})
	f.must(err)
	_, err = f.subs.Respond(f.ctx, ania.ID, res.Subscription.ID, true, nil)
	f.must(err)
	n, err := f.notifs.SendReminders(f.ctx, day("2026-11-17"))
	f.must(err)
	if n != 4 { // 2 osoby × (e-mail + push)
		t.Fatalf("liczba przypomnień: %d", n)
	}
	got := find(f.inbox(ania.ID), "płatność za 3 dni")
	if got == nil || got.Kind != domain.KindReminder || !strings.Contains(got.Body, "15,50 PLN") {
		t.Fatalf("przypomnienie uczestniczki z jej kwotą: %+v", got)
	}
}

// --- kategorie własne i typy ------------------------------------------------------------

func TestCustomCategories(t *testing.T) {
	f := newFixture(t)
	ala, ola := f.user("ala@example.com"), f.user("ola@example.com")
	c, err := f.cats.CreateOwn(f.ctx, ala.ID, CategoryInput{Name: "Siłownia"})
	f.must(err)
	if !c.IsCustom() || c.Color == "" {
		t.Fatalf("kategoria własna: %+v", c)
	}
	if _, err := f.cats.CreateOwn(f.ctx, ala.ID, CategoryInput{Name: "siłownia"}); reason(err) != "category_exists" {
		t.Fatalf("duplikat nazwy: %v", err)
	}
	if _, err := f.cats.CreateOwn(f.ctx, ala.ID, CategoryInput{Name: "Muzyka"}); reason(err) != "category_exists" {
		t.Fatal("nazwa kategorii systemowej")
	}
	if l, _ := f.cats.List(f.ctx, ola.ID); len(l) != len(domain.DefaultCategories()) {
		t.Fatal("Ola nie widzi kategorii Ali")
	}
	if _, err := f.subs.Create(f.ctx, ola.ID, SubscriptionInput{Name: "X", Amount: 1, Currency: "PLN", Cycle: "MONTHLY",
		NextPaymentDate: day("2026-12-01"), CategoryIDs: []string{c.ID}}); reason(err) != "category_unknown" {
		t.Fatalf("cudza kategoria w subskrypcji: %v", err)
	}
	if _, err := f.cats.UpdateOwn(f.ctx, ola.ID, c.ID, CategoryInput{Name: "Moja"}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("edycja cudzej kategorii")
	}
	if _, err := f.cats.Update(f.ctx, "admin", c.ID, CategoryInput{Name: "Admin"}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("administrator nie zmienia kategorii użytkowników")
	}
	sub := f.add(ala.ID, "CityFit", 119, "PLN", "MONTHLY", "2026-12-01", c.ID)
	moved, err := f.cats.DeleteOwn(f.ctx, ala.ID, c.ID)
	f.must(err)
	got, _ := f.subs.Get(f.ctx, ala.ID, sub.ID)
	if moved != 1 || got.CategoryIDs[0] != domain.CategoryOther {
		t.Fatalf("po usunięciu kategorii: %d %v", moved, got.CategoryIDs)
	}
	if admin, _ := f.cats.ListWithUsage(f.ctx); len(admin) != len(domain.DefaultCategories()) {
		t.Fatal("panel administratora pokazuje tylko kategorie systemowe")
	}
}

func TestPlanTypes(t *testing.T) {
	f := newFixture(t)
	u := f.user("ala@example.com")
	res, err := f.subs.Create(f.ctx, u.ID, SubscriptionInput{Name: "Netflix", Amount: 67, Currency: "PLN", Cycle: "MONTHLY",
		NextPaymentDate: day("2026-12-01"), TypeName: " premium "})
	f.must(err)
	if res.Subscription.TypeName != "premium" {
		t.Fatalf("typ utworzony z formularza: %q", res.Subscription.TypeName)
	}
	res2, err := f.subs.Create(f.ctx, u.ID, SubscriptionInput{Name: "Max", Amount: 40, Currency: "PLN", Cycle: "MONTHLY",
		NextPaymentDate: day("2026-12-01"), TypeName: "PREMIUM"})
	f.must(err)
	types, _ := f.types.List(f.ctx, u.ID)
	if res2.Subscription.TypeID != res.Subscription.TypeID || len(types) != 1 || types[0].Subscriptions != 2 {
		t.Fatalf("ten sam typ bez względu na wielkość liter: %+v", types)
	}
	if _, err := f.types.Create(f.ctx, u.ID, "Premium"); reason(err) != "type_exists" {
		t.Fatal("duplikat typu")
	}
	_, err = f.types.Rename(f.ctx, u.ID, types[0].ID, "Premium 4K")
	f.must(err)
	got, _ := f.subs.Get(f.ctx, u.ID, res.Subscription.ID)
	if got.TypeName != "Premium 4K" {
		t.Fatal("zmiana nazwy typu widoczna w subskrypcji")
	}
	f.must(f.types.Delete(f.ctx, u.ID, types[0].ID))
	if got, _ := f.subs.Get(f.ctx, u.ID, res.Subscription.ID); got.TypeID != "" {
		t.Fatal("subskrypcja bez typu po jego usunięciu")
	}
}

// --- katalog usług -------------------------------------------------------------------------

type fakeRef struct {
	snap *pricing.Snapshot
	err  error
}

func (r *fakeRef) Get(context.Context, bool) (*pricing.Snapshot, error) { return r.snap, r.err }

func TestCatalogWithReference(t *testing.T) {
	f := newFixture(t)
	if _, err := f.catalog.Reference(f.ctx, false); !errors.Is(err, pricing.ErrNotConfigured) {
		t.Fatalf("brak źródła: %v", err)
	}
	f.must(f.catalog.EnsureSeed(f.ctx))
	list, _ := f.catalog.List(f.ctx)
	if len(list) < 15 {
		t.Fatalf("katalog startowy: %d", len(list))
	}
	ref := &fakeRef{snap: &pricing.Snapshot{FetchedAt: f.clock.t, Services: []pricing.Service{
		{ID: "netflix", Name: "Netflix", Plans: []pricing.Plan{{ID: "standard", Name: "Standard", Cycle: domain.Monthly,
			Prices: []pricing.Price{{Country: "PL", Amount: domain.Money{Minor: 5300, Currency: domain.PLN}, VerifiedAt: f.clock.t, Origin: "scraper"}}}}},
		{ID: "tidal", Name: "Tidal", Category: "music", Website: "tidal.com", Plans: []pricing.Plan{{ID: "individual", Name: "Individual",
			Cycle: domain.Monthly, Prices: []pricing.Price{{Country: "US", Amount: domain.Money{Minor: 1099, Currency: domain.USD}}}}}},
	}}}
	f.catalog.ref = ref
	view, err := f.catalog.Reference(f.ctx, false)
	f.must(err)
	var std *PriceComparison
	for i, p := range view.Prices {
		if p.EntryID == "netflix" && p.PlanID == "standard" && p.Currency == domain.PLN {
			std = &view.Prices[i]
		}
	}
	if std == nil || std.Catalog.Minor != 4900 || std.Reference.Amount.Minor != 5300 {
		t.Fatalf("porównanie cen: %+v", std)
	}
	if len(view.NewServices) != 1 || view.NewServices[0].ID != "tidal" {
		t.Fatalf("nowe usługi: %+v", view.NewServices)
	}
	e, err := f.catalog.AcceptReference(f.ctx, "admin", "netflix", "standard", domain.PLN)
	f.must(err)
	if m, _ := findPlan(e, "standard").Price(domain.PLN); m.Minor != 5300 {
		t.Fatal("przyjęta cena referencyjna")
	}
	if m, _ := findPlan(e, "standard").Price(domain.EUR); m.Minor != 1399 {
		t.Fatal("cena w innej walucie bez zmian")
	}
	imp, err := f.catalog.ImportReference(f.ctx, "admin", "tidal")
	f.must(err)
	if imp.Active || imp.CategoryID != "music" || len(imp.Plans) != 1 {
		t.Fatalf("zaimportowana usługa (ukryta do sprawdzenia): %+v", imp)
	}
	if _, err := f.catalog.ImportReference(f.ctx, "admin", "tidal"); reason(err) != "catalog_exists" {
		t.Fatal("ponowny import")
	}
	ref.err, ref.snap = errors.New("timeout"), nil
	if _, err := f.catalog.Reference(f.ctx, true); !errors.Is(err, ErrReferenceUnavailable) {
		t.Fatalf("niedostępne źródło: %v", err)
	}
	// edycja w panelu: cena zatwierdzona przez administratora
	_, err = f.catalog.Save(f.ctx, "admin", CatalogInput{ID: "netflix", Name: "Netflix", Website: "netflix.com", CategoryID: "streaming",
		Active: true, Plans: []CatalogPlanInput{{ID: "standard", Name: "Standard", Cycle: "MONTHLY", ExternalRef: "netflix/standard",
			Prices: map[domain.Currency]float64{domain.PLN: 52.99}}}})
	f.must(err)
	got, _ := f.repos.Catalog.Get(f.ctx, "netflix")
	if m, _ := got.Plans[0].Price(domain.PLN); len(got.Plans) != 1 || m.Minor != 5299 {
		t.Fatalf("zapis administratora: %+v", got.Plans)
	}
}
