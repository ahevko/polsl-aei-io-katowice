package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/pricing"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/service"
)

// CatalogHandler - katalog usług: lista dla formularza subskrypcji
// (użytkownik) i zarządzanie katalogiem z cenami referencyjnymi
// (administrator).
type CatalogHandler struct {
	catalog *service.CatalogService
}

type catalogPriceDTO struct {
	Amount    float64   `json:"amount"`
	Currency  string    `json:"currency"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type catalogPlanDTO struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Cycle       string            `json:"cycle"`
	ExternalRef string            `json:"externalRef"`
	Prices      []catalogPriceDTO `json:"prices"`
}

type catalogEntryDTO struct {
	ID         string           `json:"id"`
	Name       string           `json:"name"`
	Website    string           `json:"website"`
	CategoryID string           `json:"categoryId"`
	Color      string           `json:"color"`
	Active     bool             `json:"active"`
	UpdatedAt  time.Time        `json:"updatedAt"`
	Plans      []catalogPlanDTO `json:"plans"`
}

func toCatalogDTO(e *domain.CatalogEntry) catalogEntryDTO {
	d := catalogEntryDTO{ID: e.ID, Name: e.Name, Website: e.Website, CategoryID: e.CategoryID, Color: e.Color, Active: e.Active,
		UpdatedAt: e.UpdatedAt, Plans: []catalogPlanDTO{}}
	for _, p := range e.Plans {
		pd := catalogPlanDTO{ID: p.ID, Name: p.Name, Cycle: string(p.Cycle), ExternalRef: p.ExternalRef, Prices: []catalogPriceDTO{}}
		for _, pr := range p.Prices {
			pd.Prices = append(pd.Prices, catalogPriceDTO{Amount: pr.Amount.Amount(), Currency: string(pr.Amount.Currency), UpdatedAt: pr.UpdatedAt})
		}
		d.Plans = append(d.Plans, pd)
	}
	return d
}

func writeCatalog(w http.ResponseWriter, list []*domain.CatalogEntry) {
	out := make([]catalogEntryDTO, 0, len(list))
	for _, e := range list {
		out = append(out, toCatalogDTO(e))
	}
	writeJSON(w, http.StatusOK, out)
}

// List - aktywne usługi (UC "Wybierz subskrypcję z katalogu").
func (h *CatalogHandler) List(w http.ResponseWriter, r *http.Request) {
	list, err := h.catalog.List(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeCatalog(w, list)
}

// AdminList - cały katalog (także ukryte usługi).
func (h *CatalogHandler) AdminList(w http.ResponseWriter, r *http.Request) {
	list, err := h.catalog.ListAll(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeCatalog(w, list)
}

type catalogRequest struct {
	Name       string `json:"name"`
	Website    string `json:"website"`
	CategoryID string `json:"categoryId"`
	Color      string `json:"color"`
	Active     bool   `json:"active"`
	Plans      []struct {
		ID          string             `json:"id"`
		Name        string             `json:"name"`
		Cycle       string             `json:"cycle"`
		ExternalRef string             `json:"externalRef"`
		Prices      map[string]float64 `json:"prices"` // waluta -> kwota
	} `json:"plans"`
}

func (req catalogRequest) toInput(id string) service.CatalogInput {
	in := service.CatalogInput{ID: id, Name: req.Name, Website: req.Website, CategoryID: req.CategoryID, Color: req.Color, Active: req.Active}
	for _, p := range req.Plans {
		pi := service.CatalogPlanInput{ID: p.ID, Name: p.Name, Cycle: p.Cycle, ExternalRef: p.ExternalRef, Prices: map[domain.Currency]float64{}}
		for cur, amount := range p.Prices {
			if amount > 0 {
				pi.Prices[domain.Currency(cur)] = amount
			}
		}
		in.Plans = append(in.Plans, pi)
	}
	return in
}

func (h *CatalogHandler) save(w http.ResponseWriter, r *http.Request, id string, status int) {
	var req catalogRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	e, err := h.catalog.Save(r.Context(), currentUser(r).Email, req.toInput(id))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, status, toCatalogDTO(e))
}

func (h *CatalogHandler) Create(w http.ResponseWriter, r *http.Request) {
	h.save(w, r, "", http.StatusCreated)
}

func (h *CatalogHandler) Update(w http.ResponseWriter, r *http.Request) {
	h.save(w, r, r.PathValue("id"), http.StatusOK)
}

func (h *CatalogHandler) Delete(w http.ResponseWriter, r *http.Request) {
	if err := h.catalog.Delete(r.Context(), currentUser(r).Email, r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type refPriceDTO struct {
	Amount     float64   `json:"amount"`
	Currency   string    `json:"currency"`
	VerifiedAt time.Time `json:"verifiedAt"`
	Origin     string    `json:"origin"`
	SourceURL  string    `json:"sourceUrl"`
}

type priceComparisonDTO struct {
	EntryID   string       `json:"entryId"`
	PlanID    string       `json:"planId"`
	Currency  string       `json:"currency"`
	Catalog   *float64     `json:"catalog"`
	Reference *refPriceDTO `json:"reference"`
}

// writeReferenceError - brak konfiguracji i niedostępne źródło to nie błędy
// serwera, tylko stan, który panel pokazuje administratorowi.
func writeReferenceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, pricing.ErrNotConfigured):
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error(), "code": "reference_not_configured"})
	case errors.Is(err, service.ErrReferenceUnavailable):
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error(), "code": "reference_unavailable"})
	default:
		writeError(w, err)
	}
}

// Reference - porównanie cen katalogu z Pricing API (?refresh=1 - pobierz od nowa).
func (h *CatalogHandler) Reference(w http.ResponseWriter, r *http.Request) {
	v, err := h.catalog.Reference(r.Context(), r.URL.Query().Get("refresh") == "1")
	if err != nil {
		writeReferenceError(w, err)
		return
	}
	prices := make([]priceComparisonDTO, 0, len(v.Prices))
	for _, p := range v.Prices {
		d := priceComparisonDTO{EntryID: p.EntryID, PlanID: p.PlanID, Currency: string(p.Currency)}
		if p.Catalog != nil {
			a := p.Catalog.Amount()
			d.Catalog = &a
		}
		if p.Reference != nil {
			d.Reference = &refPriceDTO{Amount: p.Reference.Amount.Amount(), Currency: string(p.Reference.Amount.Currency),
				VerifiedAt: p.Reference.VerifiedAt, Origin: p.Reference.Origin, SourceURL: p.Reference.SourceURL}
		}
		prices = append(prices, d)
	}
	news := make([]map[string]any, 0, len(v.NewServices))
	for _, n := range v.NewServices {
		news = append(news, map[string]any{"id": n.ID, "name": n.Name, "plans": n.Plans})
	}
	writeJSON(w, http.StatusOK, map[string]any{"fetchedAt": v.FetchedAt, "prices": prices, "newServices": news})
}

type acceptRequest struct {
	Currency string `json:"currency"` // "" = wszystkie waluty planu
}

// AcceptReference - cena referencyjna staje się ceną katalogu.
func (h *CatalogHandler) AcceptReference(w http.ResponseWriter, r *http.Request) {
	var req acceptRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	e, err := h.catalog.AcceptReference(r.Context(), currentUser(r).Email, r.PathValue("id"), r.PathValue("plan"), domain.Currency(req.Currency))
	if err != nil {
		writeReferenceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toCatalogDTO(e))
}

// ImportReference - dodaje do katalogu usługę z danych referencyjnych.
func (h *CatalogHandler) ImportReference(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ServiceID string `json:"serviceId"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	e, err := h.catalog.ImportReference(r.Context(), currentUser(r).Email, req.ServiceID)
	if err != nil {
		writeReferenceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toCatalogDTO(e))
}
