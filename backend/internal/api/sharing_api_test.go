package api

import (
	"net/http"
	"testing"
)

// TestSharingOverHTTP - subskrypcja współdzielona, kategorie własne, typy
// i katalog przez REST API.
func TestSharingOverHTTP(t *testing.T) {
	e := newEnv(t)
	ala, ola := e.register("ala@example.com"), e.register("ola@example.com")

	var cat map[string]any
	if st := ala.status("POST", "/api/categories", map[string]string{"name": "Dom"}, &cat); st != http.StatusCreated || cat["custom"] != true {
		t.Fatalf("kategoria własna: %d %v", st, cat)
	}

	body := map[string]any{"name": "Spotify Duo", "amount": 30.99, "currency": "PLN", "cycle": "MONTHLY", "nextPaymentDate": "2027-01-10",
		"categoryIds": []string{cat["id"].(string)}, "typeName": "Duo",
		"sharing": map[string]any{"ownerShare": 50, "members": []map[string]any{{"email": "ola@example.com", "share": 50}}}}
	var saved struct {
		Subscription map[string]any `json:"subscription"`
	}
	if st := ala.status("POST", "/api/subscriptions", body, &saved); st != http.StatusCreated {
		t.Fatalf("zapis: %d", st)
	}
	sub := saved.Subscription
	id := sub["id"].(string)
	if sub["role"] != "OWNER" || sub["typeName"] != "Duo" || sub["myShare"] != 50.0 || len(sub["members"].([]any)) != 1 {
		t.Fatalf("widok właściciela: %v", sub)
	}

	var mine []map[string]any
	ola.status("GET", "/api/subscriptions", nil, &mine)
	if len(mine) != 1 || mine[0]["role"] != "MEMBER" || mine[0]["myStatus"] != "PENDING" || mine[0]["canEdit"] != false ||
		mine[0]["ownerEmail"] != "ala@example.com" {
		t.Fatalf("widok zaproszonej: %v", mine)
	}
	if len(mine[0]["categoryIds"].([]any)) != 1 || mine[0]["categoryIds"].([]any)[0] == cat["id"] {
		t.Fatal("uczestnik nie widzi cudzych kategorii")
	}
	if st := ola.status("PUT", "/api/subscriptions/"+id, body, nil); st != http.StatusForbidden {
		t.Fatalf("edycja bez uprawnień: %d", st)
	}
	var resp map[string]any
	if st := ola.status("POST", "/api/subscriptions/"+id+"/respond", map[string]any{"accept": true, "categoryIds": []string{"music"}}, &resp); st != 200 ||
		resp["myStatus"] != "ACCEPTED" {
		t.Fatalf("akceptacja: %d %v", st, resp)
	}
	var sum map[string]any
	ola.status("GET", "/api/analytics/summary", nil, &sum)
	if sum["monthlyTotal"].(map[string]any)["amount"] != 15.5 {
		t.Fatalf("udział na wykresach: %v", sum["monthlyTotal"])
	}
	ala.status("GET", "/api/analytics/summary?cover=1", nil, &sum)
	if sum["coverOpen"] != true || sum["openShares"].(map[string]any)["amount"] != 0.0 {
		t.Fatalf("podsumowanie właściciela: %v", sum)
	}
	var types []map[string]any
	if ala.status("GET", "/api/plan-types", nil, &types); len(types) != 1 || types[0]["subscriptions"] != 1.0 {
		t.Fatalf("typy: %v", types)
	}
	if st := ola.status("DELETE", "/api/subscriptions/"+id, nil, nil); st != http.StatusForbidden {
		t.Fatal("usunięcie przez uczestnika")
	}
	if st := ala.status("DELETE", "/api/subscriptions/"+id, nil, nil); st != http.StatusNoContent {
		t.Fatal("usunięcie przez właściciela")
	}
	if ola.status("GET", "/api/subscriptions", nil, &mine); len(mine) != 0 {
		t.Fatal("subskrypcja znika u uczestnika")
	}

}

func TestCatalogOverHTTP(t *testing.T) {
	e := newEnv(t)
	ala := e.register("ala@example.com")
	var list []map[string]any
	if st := ala.status("GET", "/api/catalog", nil, &list); st != http.StatusOK || len(list) < 15 {
		t.Fatalf("katalog dla formularza: %d %d", st, len(list))
	}
	if st := ala.status("GET", "/api/admin/catalog", nil, nil); st != http.StatusForbidden {
		t.Fatal("katalog administratora tylko dla roli ADMIN")
	}
	adm := e.client()
	if st := adm.status("POST", "/api/auth/login", map[string]any{"email": "root@example.com", "password": "Silne-haslo-2026"}, nil); st != http.StatusOK {
		t.Fatalf("logowanie administratora: %d", st)
	}
	if st := adm.status("GET", "/api/admin/catalog", nil, &list); st != http.StatusOK || len(list) == 0 {
		t.Fatalf("katalog administratora: %d", st)
	}
	var errBody map[string]any
	if st := adm.status("GET", "/api/admin/catalog/reference", nil, &errBody); st != http.StatusServiceUnavailable ||
		errBody["code"] != "reference_not_configured" {
		t.Fatalf("brak Pricing API: %d %v", st, errBody)
	}
}
