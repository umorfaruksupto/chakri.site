package pipeline

import (
	"context"
	"testing"

	"github.com/strelov1/freehire/internal/ingest/sources"
)

func TestBangladeshGateRejectsForeignAndUnknownATSJobs(t *testing.T) {
	src := fakeSource{provider: "greenhouse", jobs: []sources.Job{
		{ExternalID: "bd", Title: "Software Engineer", Countries: []string{"bd"}},
		{ExternalID: "us", Title: "Software Engineer", Countries: []string{"us"}, FallbackCountries: []string{"bd"}},
		{ExternalID: "unknown", Title: "Software Engineer", FallbackCountries: []string{"bd"}},
		{ExternalID: "cleaner", Title: "Cleaner", Countries: []string{"bd"}},
		{ExternalID: "teacher", Title: "Lecturer", Category: "education", Countries: []string{"bd"}},
		{ExternalID: "bank", Title: "Loan Officer", Category: "finance", Countries: []string{"bd"}},
		{ExternalID: "ngo", Title: "Social Worker", Category: "administration", Countries: []string{"bd"}},
	}}
	store := &fakeStore{}
	r := Runner{Registry: registry(src), Store: store, Country: "bd"}
	stats, err := r.Run(context.Background(), []sources.CompanyEntry{{Company: "Acme", Provider: "greenhouse", Board: "acme"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(store.saved) != 4 || stats.Total().Rejected != 3 {
		t.Fatalf("saved=%d stats=%+v", len(store.saved), stats.Total())
	}
}

type countryStore struct{ fakeStore }

func (s *countryStore) StoredCountries(_ context.Context, _, id string) ([]string, error) {
	if id == "acme:bd" {
		return []string{"bd"}, nil
	}
	return []string{"us"}, nil
}

func TestBangladeshGateAlsoChecksLivenessRefreshes(t *testing.T) {
	src := fakeSource{provider: "greenhouse", jobs: []sources.Job{
		{ExternalID: "bd", SeenRefresh: true}, {ExternalID: "foreign", SeenRefresh: true},
	}}
	store := &countryStore{}
	r := Runner{Registry: registry(src), Store: store, Country: "bd"}
	if _, err := r.Run(context.Background(), []sources.CompanyEntry{{Company: "Acme", Provider: "greenhouse", Board: "acme"}}); err != nil {
		t.Fatal(err)
	}
	if len(store.touched) != 1 || store.touched[0][1] != "acme:bd" {
		t.Fatalf("refreshed=%v", store.touched)
	}
}

func TestBangladeshGateKeepsUnreadableEvidenceWithoutRefreshingForeignRows(t *testing.T) {
	src := fakeSource{provider: "greenhouse", jobs: []sources.Job{{ExternalID: "foreign", Unreadable: true}}}
	store := &countryStore{}
	r := Runner{Registry: registry(src), Store: store, Country: "bd"}
	stats, err := r.Run(context.Background(), []sources.CompanyEntry{{Company: "Acme", Provider: "greenhouse", Board: "acme"}})
	if err != nil {
		t.Fatal(err)
	}
	if stats.Total().Unreadable != 1 || len(store.refreshed) != 0 {
		t.Fatalf("stats=%+v refreshed=%v", stats.Total(), store.refreshed)
	}
}
