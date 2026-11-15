package jobview

import (
	"encoding/json"
	"testing"

	"github.com/strelov1/freehire/internal/ai/descstructure"
	"github.com/strelov1/freehire/internal/platform/db"
)

func structuredRow(version int32) db.Job {
	payload, _ := json.Marshal(descstructure.Structured{Sections: []descstructure.Section{
		{Kind: descstructure.KindSummary, Heading: "About", Paragraphs: []string{"text"}},
	}})
	return db.Job{
		PublicSlug: "x", Source: "s", ExternalID: "1", Description: "<p>text</p>",
		DescriptionStructured: payload, DescriptionStructuredVersion: version,
	}
}

func TestFromRowServesStructuredOnlyWhenStamped(t *testing.T) {
	v, err := FromRow(structuredRow(descstructure.Version))
	if err != nil {
		t.Fatal(err)
	}
	if v.DescriptionStructured == nil || len(v.DescriptionStructured.Sections) != 1 {
		t.Fatalf("stamped row not served: %+v", v.DescriptionStructured)
	}
	// Stamp 0 is "description changed since": the stale copy must not be served.
	v, err = FromRow(structuredRow(0))
	if err != nil {
		t.Fatal(err)
	}
	if v.DescriptionStructured != nil {
		t.Fatal("served a structured copy whose stamp was reset")
	}
}

func TestFromRowsDropsStructuredFromLists(t *testing.T) {
	vs, err := FromRows([]db.Job{structuredRow(descstructure.Version)})
	if err != nil {
		t.Fatal(err)
	}
	if vs[0].DescriptionStructured != nil {
		t.Fatal("list projection carries the structured description")
	}
}
