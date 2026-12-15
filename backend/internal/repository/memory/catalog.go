package memory

import (
	"context"
	"sort"
	"strings"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/repository"
)

var (
	_ repository.PlanTypeRepository = (*PlanTypeRepository)(nil)
	_ repository.CatalogRepository  = (*CatalogRepository)(nil)
)

// --- typy subskrypcji ------------------------------------------------------------

type PlanTypeRepository struct{ s *Store }

func (r *PlanTypeRepository) ListByUser(_ context.Context, userID string) ([]*domain.PlanType, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	var out []*domain.PlanType
	for _, t := range r.s.planTypes {
		if t.UserID == userID {
			t := t
			out = append(out, &t)
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

func (r *PlanTypeRepository) Get(_ context.Context, id string) (*domain.PlanType, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	t, ok := r.s.planTypes[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return &t, nil
}

func (r *PlanTypeRepository) Add(_ context.Context, t *domain.PlanType) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	r.s.planTypes[t.ID] = *t
	return nil
}

func (r *PlanTypeRepository) Update(_ context.Context, t *domain.PlanType) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if _, ok := r.s.planTypes[t.ID]; !ok {
		return domain.ErrNotFound
	}
	r.s.planTypes[t.ID] = *t
	return nil
}

// Delete usuwa typ; subskrypcje tracą typ (jak ON DELETE SET NULL).
func (r *PlanTypeRepository) Delete(_ context.Context, id string) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if _, ok := r.s.planTypes[id]; !ok {
		return domain.ErrNotFound
	}
	delete(r.s.planTypes, id)
	for sid, sub := range r.s.subscriptions {
		if sub.TypeID == id {
			sub.TypeID = ""
			r.s.subscriptions[sid] = sub
		}
	}
	return nil
}

func (r *PlanTypeRepository) CountUsage(_ context.Context, id string) (int, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	n := 0
	for _, sub := range r.s.subscriptions {
		if sub.TypeID == id {
			n++
		}
	}
	return n, nil
}

// --- katalog usług ---------------------------------------------------------------

type CatalogRepository struct{ s *Store }

func cloneEntry(e domain.CatalogEntry) *domain.CatalogEntry {
	plans := make([]domain.CatalogPlan, len(e.Plans))
	for i, p := range e.Plans {
		p.Prices = append([]domain.CatalogPrice{}, p.Prices...)
		plans[i] = p
	}
	e.Plans = plans
	return &e
}

func (r *CatalogRepository) List(_ context.Context, activeOnly bool) ([]*domain.CatalogEntry, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	out := []*domain.CatalogEntry{}
	for _, e := range r.s.catalog {
		if !activeOnly || e.Active {
			out = append(out, cloneEntry(e))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (r *CatalogRepository) Get(_ context.Context, id string) (*domain.CatalogEntry, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	e, ok := r.s.catalog[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return cloneEntry(e), nil
}

func (r *CatalogRepository) Save(_ context.Context, e *domain.CatalogEntry) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	r.s.catalog[e.ID] = *cloneEntry(*e)
	return nil
}

func (r *CatalogRepository) Delete(_ context.Context, id string) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	if _, ok := r.s.catalog[id]; !ok {
		return domain.ErrNotFound
	}
	delete(r.s.catalog, id)
	return nil
}

func (r *CatalogRepository) Count(_ context.Context) (int, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	return len(r.s.catalog), nil
}
