package pipeline

import (
	"context"
	"fmt"
	"slices"

	"github.com/strelov1/freehire/internal/ingest/sources"
)

// StoredCountryLookup keeps liveness-only refreshes under the same country gate
// as newly hydrated postings. An unknown row must be hydrated before admission.
type StoredCountryLookup interface {
	StoredCountries(context.Context, string, string) ([]string, error)
}

func (r Runner) admitStoredCountry(ctx context.Context, e sources.CompanyEntry, j sources.Job, t *boardTally) bool {
	allowed, err := r.matchesStoredCountry(ctx, e, j)
	if err != nil {
		t.st.Skipped++
		if t.firstErr == nil {
			t.firstErr = err
		}
		return false
	}
	if !allowed {
		t.rej.candidate()
		t.rej.reject(j.Title)
	}
	return allowed
}

func (r Runner) matchesStoredCountry(ctx context.Context, e sources.CompanyEntry, j sources.Job) (bool, error) {
	if r.Country == "" {
		return true, nil
	}
	lookup, ok := r.Store.(StoredCountryLookup)
	if !ok {
		return false, fmt.Errorf("country-scoped ingestion requires StoredCountryLookup")
	}
	source, id := jobIdentity(e, j)
	countries, err := lookup.StoredCountries(ctx, source, id)
	if err != nil {
		return false, err
	}
	return slices.Contains(countries, r.Country), nil
}
