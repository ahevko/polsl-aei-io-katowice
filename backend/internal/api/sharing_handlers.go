package api

import (
	"net/http"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/service"
)

// --- subskrypcje współdzielone ------------------------------------------------------

// Respond - UC "Odpowiedz na zaproszenie": {"accept": true, "categoryIds": [...]}.
func (h *SubscriptionHandler) Respond(w http.ResponseWriter, r *http.Request) {
	var req respondRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	s, err := h.subs.Respond(r.Context(), currentUser(r).ID, r.PathValue("id"), req.Accept, req.CategoryIDs)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toSubscriptionDTO(s, currentUser(r).ID))
}

// SetCategories - zmiana własnych kategorii subskrypcji (np. przez uczestnika).
func (h *SubscriptionHandler) SetCategories(w http.ResponseWriter, r *http.Request) {
	var req categoriesRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	s, err := h.subs.SetCategories(r.Context(), currentUser(r).ID, r.PathValue("id"), req.CategoryIDs)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toSubscriptionDTO(s, currentUser(r).ID))
}

// --- kategorie i typy użytkownika -----------------------------------------------------

// PersonalDictionaryHandler - własne kategorie i typy subskrypcji użytkownika.
type PersonalDictionaryHandler struct {
	categories *service.CategoryService
	types      *service.PlanTypeService
}

func (h *PersonalDictionaryHandler) CreateCategory(w http.ResponseWriter, r *http.Request) {
	var req categoryRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	c, err := h.categories.CreateOwn(r.Context(), currentUser(r).ID, service.CategoryInput{Name: req.Name, Color: req.Color})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toCategoryDTO(*c))
}

func (h *PersonalDictionaryHandler) UpdateCategory(w http.ResponseWriter, r *http.Request) {
	var req categoryRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	c, err := h.categories.UpdateOwn(r.Context(), currentUser(r).ID, r.PathValue("id"), service.CategoryInput{Name: req.Name, Color: req.Color})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toCategoryDTO(*c))
}

func (h *PersonalDictionaryHandler) DeleteCategory(w http.ResponseWriter, r *http.Request) {
	moved, err := h.categories.DeleteOwn(r.Context(), currentUser(r).ID, r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"moved": moved})
}

type planTypeDTO struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Subscriptions int    `json:"subscriptions"`
}

func (h *PersonalDictionaryHandler) Types(w http.ResponseWriter, r *http.Request) {
	list, err := h.types.List(r.Context(), currentUser(r).ID)
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]planTypeDTO, 0, len(list))
	for _, t := range list {
		out = append(out, planTypeDTO{ID: t.ID, Name: t.Name, Subscriptions: t.Subscriptions})
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *PersonalDictionaryHandler) CreateType(w http.ResponseWriter, r *http.Request) {
	var req nameRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	t, err := h.types.Create(r.Context(), currentUser(r).ID, req.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, planTypeDTO{ID: t.ID, Name: t.Name})
}

func (h *PersonalDictionaryHandler) RenameType(w http.ResponseWriter, r *http.Request) {
	var req nameRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, err)
		return
	}
	t, err := h.types.Rename(r.Context(), currentUser(r).ID, r.PathValue("id"), req.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, planTypeDTO{ID: t.ID, Name: t.Name})
}

func (h *PersonalDictionaryHandler) DeleteType(w http.ResponseWriter, r *http.Request) {
	if err := h.types.Delete(r.Context(), currentUser(r).ID, r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
