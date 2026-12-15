package service

import (
	"errors"
	"testing"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
)

// --- subskrypcje współdzielone -------------------------------------------------------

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
	sub := f.add(ala.ID, "CityFit", 119, "PLN", "MONTHLY", "2026-12-01", c.ID)
	moved, err := f.cats.DeleteOwn(f.ctx, ala.ID, c.ID)
	f.must(err)
	got, _ := f.subs.Get(f.ctx, ala.ID, sub.ID)
	if moved != 1 || got.CategoryIDs[0] != domain.CategoryOther {
		t.Fatalf("po usunięciu kategorii: %d %v", moved, got.CategoryIDs)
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
