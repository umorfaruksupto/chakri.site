package pgsearch

import (
	"strings"
	"testing"

	"github.com/strelov1/freehire/internal/search/search"
)

func TestTranslateBuiltFilters(t *testing.T) {
	filter := search.Filter(
		[]string{search.Eq("work_mode", "remote"), search.Eq("work_mode", "hybrid")},
		[]string{search.InStrings("countries", []string{"BD", "IN"})},
		[]string{search.Neq("skills", "go")},
		[]string{search.IsNotEmpty("regions")},
		[]string{search.Gte("enrichment.salary_min", 1000)},
		[]string{search.NotIn("id", []int64{1, 2})},
		[]string{search.EqBool("remote", true)},
	)
	sql, args, err := translate(filter, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"j.work_mode = $1", "j.countries && $3::text[]", "NOT ($4 = ANY(j.skills))", "coalesce(cardinality(j.regions), 0) > 0", "::numeric >= $5::numeric", "NOT (j.id = ANY($6::bigint[]))", "coalesce(j.remote, false)"} {
		if !strings.Contains(sql, want) {
			t.Errorf("sql lacks %q:\n%s", want, sql)
		}
	}
	if len(args) != 6 {
		t.Errorf("args = %d, want 6: %v", len(args), args)
	}
}

func TestTranslateQuotesAreBoundNotInlined(t *testing.T) {
	sql, args, err := translate(search.Filter([]string{search.Eq("category", `x" OR 1=1 --`)}), 0)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sql, "1=1") || len(args) != 1 || args[0] != `x" OR 1=1 --` {
		t.Fatalf("value leaked into SQL: %s %v", sql, args)
	}
}

func TestTranslateNestedGroupsAndNot(t *testing.T) {
	sql, _, err := translate(search.Filter([]string{`(work_mode = "remote" AND (regions = "asia" OR regions = "eu"))`, `NOT is_tech = true`}), 3)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sql, "$4") || !strings.Contains(sql, "NOT") {
		t.Fatalf("unexpected sql: %s", sql)
	}
}

func TestTranslateUnknownAttributeIsDropped(t *testing.T) {
	sql, args, err := translate(search.Filter([]string{`mystery = "x"`}), 0)
	if err != nil || len(args) != 0 || !strings.Contains(sql, "TRUE") {
		t.Fatalf("got %q %v %v", sql, args, err)
	}
}

func TestTextClause(t *testing.T) {
	sql, args := textClause(`engineer -intern "python"`, 2)
	if len(args) != 3 || !strings.Contains(sql, "$3") || !strings.Contains(sql, "$5") || !strings.Contains(sql, "NOT (") {
		t.Fatalf("got %q %v", sql, args)
	}
	if got, _ := textClause("  ", 0); got != "TRUE" {
		t.Fatalf("empty query = %q", got)
	}
}

func TestSectorFilterReadsTheSource(t *testing.T) {
	sql, args, err := translate(search.Filter([]string{search.Eq("sector", "government")}), 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"j.source IN (", "'bdgovtjob'", "'teletalk_portal'", "$1"} {
		if !strings.Contains(sql, want) {
			t.Errorf("sql lacks %q:\n%s", want, sql)
		}
	}
	if len(args) != 1 || args[0] != "government" {
		t.Errorf("args = %v, want [government]", args)
	}
}
