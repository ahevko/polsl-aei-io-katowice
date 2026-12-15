package repotest

import (
	"context"
	"errors"
	"testing"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
)

// runSharing - kategorie własne, typy subskrypcji i subskrypcje współdzielone.
func runSharing(t *testing.T, ctx context.Context, newRepos func(t *testing.T) repository.Repositories) {
	t.Run("custom_categories", func(t *testing.T) {
		r := newRepos(t)
		u, s := seed(t, ctx, r)
		other, _ := domain.NewUser("ola@example.com", "hash", "pl", now)
		must(t, r.Users.Add(ctx, other))
		mine := domain.Category{ID: domain.NewUserCategoryID(), OwnerID: u.ID, Name: "Siłownia", Color: "#2563EB", Position: 100}
		must(t, r.Categories.Add(ctx, mine))
		if cats, _ := r.Categories.List(ctx, u.ID); len(cats) != len(domain.DefaultCategories())+1 || cats[len(cats)-1].ID != mine.ID {
			t.Fatalf("lista z kategorią własną: %v", cats)
		}
		if cats, _ := r.Categories.List(ctx, other.ID); len(cats) != len(domain.DefaultCategories()) {
			t.Fatal("cudza kategoria nie powinna być widoczna")
		}
		if ok, _ := r.Categories.ExistAll(ctx, other.ID, []string{mine.ID}); ok {
			t.Fatal("ExistAll z cudzą kategorią")
		}
		if n, _ := r.Categories.CountByOwner(ctx, u.ID); n != 1 {
			t.Fatalf("CountByOwner %d", n)
		}
		s.CategoryIDs = []string{mine.ID}
		must(t, r.Subscriptions.Update(ctx, s))
		if n, _ := r.Subscriptions.ReassignCategory(ctx, mine.ID, domain.CategoryOther); n != 1 {
			t.Fatalf("ReassignCategory %d", n)
		}
		must(t, r.Categories.Delete(ctx, mine.ID))
		got, _ := r.Subscriptions.GetByID(ctx, s.ID)
		if len(got.CategoryIDs) != 1 || got.CategoryIDs[0] != domain.CategoryOther {
			t.Fatalf("kategorie po usunięciu: %v", got.CategoryIDs)
		}
	})

	t.Run("plan_types", func(t *testing.T) {
		r := newRepos(t)
		u, s := seed(t, ctx, r)
		pt, err := domain.NewPlanType(u.ID, "Premium", now)
		must(t, err)
		must(t, r.PlanTypes.Add(ctx, pt))
		s.TypeID = pt.ID
		must(t, r.Subscriptions.Update(ctx, s))
		got, _ := r.Subscriptions.GetByID(ctx, s.ID)
		if got.TypeID != pt.ID || got.TypeName != "Premium" {
			t.Fatalf("typ subskrypcji: %q %q", got.TypeID, got.TypeName)
		}
		if n, _ := r.PlanTypes.CountUsage(ctx, pt.ID); n != 1 {
			t.Fatal("CountUsage")
		}
		must(t, pt.Rename("Premium 4K"))
		must(t, r.PlanTypes.Update(ctx, pt))
		if list, _ := r.PlanTypes.ListByUser(ctx, u.ID); len(list) != 1 || list[0].Name != "Premium 4K" {
			t.Fatalf("ListByUser %v", list)
		}
		must(t, r.PlanTypes.Delete(ctx, pt.ID))
		if got, _ := r.Subscriptions.GetByID(ctx, s.ID); got.TypeID != "" || got.TypeName != "" {
			t.Fatal("po usunięciu typu subskrypcja zostaje bez typu")
		}
	})

	t.Run("shared_subscription", func(t *testing.T) {
		r := newRepos(t)
		u, s := seed(t, ctx, r)
		ola, _ := domain.NewUser("ola@example.com", "hash", "pl", now)
		must(t, r.Users.Add(ctx, ola))
		_, err := s.SetShares(6000, []domain.ShareInput{{UserID: ola.ID, ShareBP: 4000, CanEdit: true}}, now)
		must(t, err)
		must(t, r.Subscriptions.Update(ctx, s))
		list, _ := r.Subscriptions.ListByUser(ctx, ola.ID)
		if len(list) != 1 || list[0].OwnerShareBP != 6000 || len(list[0].Members) != 1 {
			t.Fatalf("subskrypcja u uczestnika: %+v", list)
		}
		m := list[0].Members[0]
		if m.Email != "ola@example.com" || m.Status != domain.MemberPending || !m.CanEdit || m.ShareBP != 4000 {
			t.Fatalf("uczestnik: %+v", m)
		}
		sub := list[0]
		must(t, sub.Respond(ola.ID, true, []string{"music"}, now))
		must(t, r.Subscriptions.Update(ctx, sub))
		got, _ := r.Subscriptions.GetByID(ctx, s.ID)
		if got.Members[0].Status != domain.MemberAccepted || got.Members[0].RespondedAt == nil ||
			len(got.Members[0].CategoryIDs) != 1 || got.Members[0].CategoryIDs[0] != "music" || len(got.CategoryIDs) != 2 {
			t.Fatalf("akceptacja i kategorie uczestnika: %+v / %v", got.Members[0], got.CategoryIDs)
		}
		if n, _ := r.Subscriptions.CountByCategory(ctx, "music"); n != 1 {
			t.Fatalf("CountByCategory z kategorią uczestnika: %d", n)
		}
		ps := domain.PaymentsFor(got, day("2026-12-15"), domain.SourceWorker, now)
		for _, p := range ps {
			must(t, r.Payments.Add(ctx, p))
		}
		mine, _ := r.Payments.ListByUser(ctx, ola.ID, repository.PaymentQuery{})
		if len(mine) != 1 || mine[0].Amount.Minor != 2000 || mine[0].Total.Minor != 4999 || mine[0].ShareBP != 4000 || mine[0].GroupID == "" {
			t.Fatalf("udział w płatności: %+v", mine)
		}
		owner, _ := r.Payments.ListByUser(ctx, u.ID, repository.PaymentQuery{})
		if len(owner) != 1 || owner[0].Amount.Minor != 2999 || owner[0].Covered.Minor != 2999 {
			t.Fatalf("wpis właściciela: %+v", owner)
		}
		// usunięcie konta uczestnika usuwa go z subskrypcji
		must(t, r.Payments.DeleteByUser(ctx, ola.ID))
		must(t, r.Users.Delete(ctx, ola.ID))
		if got, _ := r.Subscriptions.GetByID(ctx, s.ID); len(got.Members) != 0 {
			t.Fatal("uczestnik po usunięciu konta")
		}
	})
}

// runCatalog - katalog usług z planami i cenami w walutach.
func runCatalog(t *testing.T, ctx context.Context, newRepos func(t *testing.T) repository.Repositories) {
	t.Run("catalog", func(t *testing.T) {
		r := newRepos(t)
		seed(t, ctx, r)
		e := &domain.CatalogEntry{ID: "netflix", Name: "Netflix", Website: "netflix.com", CategoryID: "streaming", Active: true, UpdatedAt: now,
			Plans: []domain.CatalogPlan{{Name: "Standard", Cycle: domain.Monthly, ExternalRef: "netflix/standard"}, {Name: "Premium", Cycle: domain.Monthly}}}
		must(t, e.Plans[0].SetPrice(domain.PLN, 4900, now))
		must(t, e.Plans[0].SetPrice(domain.EUR, 1399, now))
		must(t, e.Validate())
		must(t, r.Catalog.Save(ctx, e))
		hidden := &domain.CatalogEntry{ID: "tidal", Name: "Tidal", UpdatedAt: now, Plans: []domain.CatalogPlan{{Name: "HiFi", Cycle: domain.Monthly}}}
		must(t, hidden.Validate())
		must(t, r.Catalog.Save(ctx, hidden))
		if list, _ := r.Catalog.List(ctx, true); len(list) != 1 || list[0].ID != "netflix" {
			t.Fatalf("tylko aktywne: %v", list)
		}
		got, err := r.Catalog.Get(ctx, "netflix")
		must(t, err)
		if len(got.Plans) != 2 || got.Plans[0].ID != "standard" || got.Website != "https://netflix.com" {
			t.Fatalf("plany: %+v", got)
		}
		if m, ok := got.Plans[0].Price(domain.EUR); !ok || m.Minor != 1399 {
			t.Fatalf("cena EUR: %v %v", m, ok)
		}
		must(t, got.Plans[0].SetPrice(domain.EUR, 0, now)) // usunięcie ceny
		got.Plans = got.Plans[:1]
		must(t, r.Catalog.Save(ctx, got))
		got, _ = r.Catalog.Get(ctx, "netflix")
		if len(got.Plans) != 1 || len(got.Plans[0].Prices) != 1 {
			t.Fatalf("po zmianie: %+v", got.Plans)
		}
		if n, _ := r.Catalog.Count(ctx); n != 2 {
			t.Fatal("Count")
		}
		must(t, r.Catalog.Delete(ctx, "tidal"))
		if _, err := r.Catalog.Get(ctx, "tidal"); !errors.Is(err, domain.ErrNotFound) {
			t.Fatal("Get po usunięciu")
		}
	})
}
