package search

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"
)

func TestKeywordSynonymsAreBidirectionalAndSpecific(t *testing.T) {
	synonyms := keywordSynonyms()
	for _, pair := range [][2]string{{"lecturer", "প্রভাষক"}, {"dhaka", "ঢাকা"}, {"chittagong", "chattogram"}, {"engineer", "প্রকৌশলী"}} {
		if !slices.Contains(synonyms[pair[0]], pair[1]) || !slices.Contains(synonyms[pair[1]], pair[0]) {
			t.Errorf("missing equivalent: %v", pair)
		}
	}
	// Different professions and seniorities are not interchangeable.
	for _, pair := range [][2]string{{"lecturer", "professor"}, {"engineer", "technician"}, {"assistant", "officer"}} {
		if slices.Contains(synonyms[pair[0]], pair[1]) {
			t.Errorf("overbroad equivalent: %v", pair)
		}
	}
	if !reflect.DeepEqual(facetSettings().Synonyms, synonyms) {
		t.Fatal("rebuild and live sync vocabularies differ")
	}
}

func TestMergeKeywordSynonymsPreservesCustomEntriesWithoutMutatingInput(t *testing.T) {
	live := map[string][]string{"golang": {"go"}, "lecturer": {"instructor"}}
	wanted := map[string][]string{"lecturer": {"প্রভাষক"}}
	merged, changed := mergeKeywordSynonyms(live, wanted)
	if !changed || !slices.Contains(merged["lecturer"], "instructor") || !slices.Contains(merged["lecturer"], "প্রভাষক") || !reflect.DeepEqual(merged["golang"], live["golang"]) {
		t.Fatalf("merged: %v changed=%v", merged, changed)
	}
	if len(live["lecturer"]) != 1 {
		t.Fatal("mutated live input")
	}
	if _, changed := mergeKeywordSynonyms(merged, wanted); changed {
		t.Fatal("unchanged vocabulary would reindex again")
	}
}

func TestSyncKeywordSynonymsPatchesOnlySynonymsAndWaits(t *testing.T) {
	live := map[string][]string{"golang": {"go"}}
	updates, waits := 0, 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/indexes/jobs/settings/synonyms":
			_ = json.NewEncoder(w).Encode(live)
		case r.Method == http.MethodPut && r.URL.Path == "/indexes/jobs/settings/synonyms":
			updates++
			if err := json.NewDecoder(r.Body).Decode(&live); err != nil {
				t.Error(err)
			}
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"taskUid":1,"status":"enqueued","type":"settingsUpdate"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/tasks/1":
			waits++
			_, _ = w.Write([]byte(`{"uid":1,"status":"succeeded","type":"settingsUpdate"}`))
		default:
			t.Errorf("unexpected operation %s %s", r.Method, r.URL.Path)
			http.Error(w, `{}`, http.StatusBadRequest)
		}
	}))
	defer server.Close()
	client := NewClient(server.URL, "local-test-key")
	for range 2 {
		if err := client.SyncKeywordSynonyms(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if updates != 1 || waits != 1 {
		t.Fatalf("updates=%d waits=%d", updates, waits)
	}
	if !slices.Contains(live["lecturer"], "প্রভাষক") || !slices.Contains(live["golang"], "go") {
		t.Fatalf("live synonyms: %v", live)
	}
}

func TestSyncKeywordSynonymsReportsFailedTask(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/indexes/jobs/settings/synonyms":
			if r.Method == http.MethodGet {
				_, _ = w.Write([]byte(`{}`))
				return
			}
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"taskUid":1}`))
		case "/tasks/1":
			_, _ = w.Write([]byte(`{"uid":1,"status":"failed","error":{"message":"disk full","code":"no_space_left_on_device"}}`))
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
		}
	}))
	defer server.Close()
	if err := NewClient(server.URL, "local-test-key").SyncKeywordSynonyms(context.Background()); err == nil {
		t.Fatal("failed task reported as successful")
	}
}
