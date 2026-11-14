package search

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// keywordSynonyms bridges common Bangla job titles and local place spellings.
// These are explicit equivalents, not model-generated query rewrites: a query
// keeps its field restrictions, filters, phrase syntax, and ordinary ranking.
func keywordSynonyms() map[string][]string {
	groups := [][]string{
		{"engineer", "প্রকৌশলী", "ইঞ্জিনিয়ার", "ইঞ্জিনিয়ার"},
		{"software", "সফটওয়্যার", "সফটওয়্যার", "সফ্টওয়্যার"},
		{"developer", "ডেভেলপার"},
		{"programmer", "প্রোগ্রামার"},
		{"lecturer", "প্রভাষক"},
		{"professor", "অধ্যাপক"},
		{"teacher", "শিক্ষক"},
		{"accountant", "হিসাবরক্ষক"},
		{"officer", "কর্মকর্তা"},
		{"manager", "ব্যবস্থাপক"},
		{"assistant", "সহকারী"},
		{"senior", "সিনিয়র", "সিনিয়র"},
		{"junior", "জুনিয়র", "জুনিয়র"},
		{"nurse", "নার্স"},
		{"pharmacist", "ফার্মাসিস্ট"},
		{"technician", "টেকনিশিয়ান", "টেকনিশিয়ান"},
		{"dhaka", "ঢাকা"},
		{"chattogram", "chittagong", "চট্টগ্রাম"},
		{"cumilla", "comilla", "কুমিল্লা"},
		{"barishal", "barisal", "বরিশাল"},
		{"jashore", "jessore", "যশোর"},
		{"bogura", "bogra", "বগুড়া", "বগুড়া"},
		{"sylhet", "সিলেট"},
		{"khulna", "খুলনা"},
		{"rajshahi", "রাজশাহী"},
		{"rangpur", "রংপুর"},
		{"mymensingh", "ময়মনসিংহ", "ময়মনসিংহ"},
		{"gazipur", "গাজীপুর"},
		{"narayanganj", "নারায়ণগঞ্জ", "নারায়ণগঞ্জ"},
	}
	result := map[string][]string{}
	for _, group := range groups {
		for i := range group {
			group[i] = norm.NFC.String(strings.ToLower(group[i]))
		}
		slices.Sort(group)
		group = slices.Compact(group)
		for _, word := range group {
			for _, synonym := range group {
				if word != synonym {
					result[word] = append(result[word], synonym)
				}
			}
		}
	}
	return result
}

// SyncKeywordSynonyms applies the repository's keyword vocabulary to an existing
// index. It patches only synonyms, preserves operator additions, waits for the
// task, and avoids re-indexing when nothing changed. It never resets embedders.
func (c *Client) SyncKeywordSynonyms(ctx context.Context) error {
	live, err := c.facet.GetSynonymsWithContext(ctx)
	if err != nil {
		return fmt.Errorf("search: read keyword synonyms: %w", err)
	}
	merged, changed := mergeKeywordSynonyms(*live, keywordSynonyms())
	if !changed {
		return nil
	}
	task, err := c.facet.UpdateSynonymsWithContext(ctx, &merged)
	if err != nil {
		return fmt.Errorf("search: update keyword synonyms: %w", err)
	}
	return c.awaitTask(ctx, c.facet, task.TaskUID)
}

func mergeKeywordSynonyms(live, wanted map[string][]string) (map[string][]string, bool) {
	merged := make(map[string][]string, len(live)+len(wanted))
	for key, values := range live {
		merged[key] = slices.Clone(values)
	}
	changed := false
	for key, values := range wanted {
		for _, value := range values {
			if !slices.Contains(merged[key], value) {
				merged[key] = append(merged[key], value)
				changed = true
			}
		}
		slices.Sort(merged[key])
	}
	return merged, changed
}
