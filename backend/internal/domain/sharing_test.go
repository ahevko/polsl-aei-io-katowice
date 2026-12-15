package domain

import (
	"testing"
	"time"
)

func TestShareCalculations(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	price, _ := NewMoney(60, PLN)
	s, err := NewSubscription("owner", "Netflix", price, Monthly, now, []string{"streaming"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if s.ShareFor("owner", false) != FullShare || s.IsShared() {
		t.Fatal("subskrypcja bez uczestników - 100% u właściciela")
	}
	if _, err := s.SetShares(5000, []ShareInput{{UserID: "a", ShareBP: 3000}, {UserID: "b", ShareBP: 3000}}, now); err == nil {
		t.Fatal("suma 110% powinna być błędem")
	}
	if _, err := s.SetShares(5000, []ShareInput{{UserID: "a", ShareBP: 5000}, {UserID: "a", ShareBP: 0}}, now); err == nil {
		t.Fatal("duplikat i zerowy udział")
	}
	ch, err := s.SetShares(ParseShare(33.34), []ShareInput{{UserID: "a", ShareBP: ParseShare(33.33)}, {UserID: "b", ShareBP: ParseShare(33.33)}}, now)
	if err != nil || len(ch.Invited) != 2 || !ch.Changed {
		t.Fatalf("podział na trzy: %v %+v", err, ch)
	}
	if s.CountsFor("a") || s.ShareFor("a", false) != 0 {
		t.Fatal("oczekujący uczestnik nie liczy się w statystykach")
	}
	if err := s.Respond("a", true, nil, now); err != nil || s.Member("a").CategoryIDs[0] != CategoryOther {
		t.Fatalf("akceptacja: %v", err)
	}
	if err := s.Respond("b", false, nil, now); err != nil {
		t.Fatal(err)
	}
	if got := s.PriceFor("a", false); got.Minor != 2000 {
		t.Fatalf("udział A: %d", got.Minor)
	}
	if got := s.PriceFor("owner", false); got.Minor != 2000 {
		t.Fatalf("udział właściciela: %d", got.Minor)
	}
	if got := s.PriceFor("owner", true); got.Minor != 4000 || s.OpenShareBP() != 3333 {
		t.Fatalf("właściciel pokrywa odrzucony udział: %d / %d", got.Minor, s.OpenShareBP())
	}
	ps := PaymentsFor(s, now, SourceWorker, now)
	if len(ps) != 2 || ps[0].GroupID != ps[1].GroupID || ps[0].Covered.Minor != 4000 || ps[1].Amount.Minor != 2000 {
		t.Fatalf("wpisy płatności: %+v %+v", ps[0], ps[1])
	}
	// zmiana udziału jednej osoby - ponownie akceptuje tylko ona
	ch, _ = s.SetShares(3334, []ShareInput{{UserID: "a", ShareBP: 3333}, {UserID: "b", ShareBP: 3333, Reinvite: true}}, now)
	if len(ch.ShareChanged) != 0 || len(ch.Invited) != 1 || s.Member("b").Status != MemberPending {
		t.Fatalf("ponowne zaproszenie: %+v", ch)
	}
	if got := s.RequestReacceptance(nil, "a", nil, now); len(got) != 1 || got[0] != "b" || s.Member("a").Status != MemberAccepted {
		t.Fatalf("ponowna akceptacja poza edytującym: %v", got)
	}
	ch, _ = s.SetShares(FullShare, nil, now)
	if len(ch.Removed) != 2 || s.IsShared() {
		t.Fatal("usunięcie uczestników")
	}
}

func TestCatalogEntryValidate(t *testing.T) {
	now := time.Now()
	e := &CatalogEntry{ID: "spotify", Name: "Spotify", Plans: []CatalogPlan{{Name: "Duo", Cycle: Monthly}, {Name: "Duo", Cycle: Monthly}}}
	if err := e.Validate(); err == nil {
		t.Fatal("dwa plany o tej samej nazwie")
	}
	e.Plans = e.Plans[:1]
	if err := e.Plans[0].SetPrice(EUR, 1499, now); err != nil || e.Validate() != nil || e.Plans[0].ID != "duo" {
		t.Fatalf("poprawna usługa: %+v", e)
	}
	if err := e.Plans[0].SetPrice("XX", 100, now); err == nil {
		t.Fatal("niepoprawna waluta")
	}
}
