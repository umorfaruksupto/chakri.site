//go:build integration

package search

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/strelov1/freehire/internal/platform/db"
)

func TestIntegration_BangladeshKeywordSearch(t *testing.T) {
	ctx := context.Background()
	client := startMeili(t)
	if err := client.EnsureIndex(ctx); err != nil {
		t.Fatal(err)
	}
	rows := []db.Job{
		{ID: 1, Title: "Lecturer", Company: "University A", Location: "Dhaka", Countries: []string{"bd"}, Category: "education", Description: "Teach computer science."},
		{ID: 2, Title: "প্রভাষক", Company: "University B", Location: "চট্টগ্রাম", Countries: []string{"bd"}, Category: "education", Description: "Teach mathematics."},
		{ID: 3, Title: "Lecturer", Company: "University C", Location: "London", Countries: []string{"gb"}, Category: "education", Description: "Teach physics."},
		{ID: 4, Title: "Lecturer", Company: "University D", Location: "Dhaka", Countries: []string{"bd"}, Category: "education", Description: "Teach chemistry."},
	}
	docs := make([]JobDocument, 0, len(rows))
	for _, row := range rows {
		doc, err := FromJob(row, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		if row.ID == 4 {
			doc.IsClosed = true
		}
		docs = append(docs, doc)
	}
	if err := client.IndexJobs(ctx, docs); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		query  string
		fields []string
		ids    []int64
	}{
		{"প্রভাষক", nil, []int64{1, 2}},
		{"lecturer", nil, []int64{1, 2}},
		{"Chittagong", []string{"location"}, []int64{2}},
		{"ঢাকা", []string{"location"}, []int64{1}},
		{"ঢাকা", []string{"title"}, []int64{}},
	} {
		t.Run(tc.query+"/"+strings.Join(tc.fields, ","), func(t *testing.T) {
			res, err := client.Search(ctx, SearchParams{Query: tc.query, QFields: tc.fields, Filter: `countries = "bd"`, Limit: 20})
			if err != nil {
				t.Fatal(err)
			}
			ids := make([]int64, 0, len(res.Hits))
			for _, hit := range res.Hits {
				ids = append(ids, hit.ID)
			}
			slices.Sort(ids)
			if !reflect.DeepEqual(ids, tc.ids) {
				t.Fatalf("got ids %v, want %v", ids, tc.ids)
			}
		})
	}
}
