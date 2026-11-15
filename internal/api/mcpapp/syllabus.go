package mcpapp

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/text/unicode/norm"
)

// The reviewed exam syllabi the website serves at /syllabi. scripts/publish_syllabi.py writes
// these two files beside the website's own, so both read one publication and cannot disagree.
//
//go:embed syllabusdata/catalog.json syllabusdata/pages.json
var syllabusFS embed.FS

const (
	toolSearchSyllabi = "search_syllabi"
	toolGetSyllabus   = "get_syllabus"

	syllabusDefaultHits = 5
	syllabusMaxHits     = 20
	syllabusSnippetLen  = 240
	// syllabusPageMaxChars bounds one page's text: the text is unverified extraction and a
	// model gains nothing from a whole page of it that the original PDF does not say better.
	syllabusPageMaxChars = 6000
)

// SyllabusSearchInput is what search_syllabi reads.
type SyllabusSearchInput struct {
	Query  string `json:"query,omitempty" jsonschema:"exam, subject, role or any phrase from a syllabus, in English or Bangla, e.g. BCS, NTRCA, assistant judge, বিসিএস, mathematics; empty lists every edition"`
	Family string `json:"family,omitempty" jsonschema:"keep one exam family only: BCS, Non-cadre, NTRCA, Primary teaching or Judicial service"`
	Limit  int    `json:"limit,omitempty" jsonschema:"how many editions to return, up to 20"`
}

// SyllabusHit is a place inside an edition where the query was found.
type SyllabusHit struct {
	Page    int    `json:"page" jsonschema:"page number inside the original PDF"`
	Snippet string `json:"snippet" jsonschema:"extracted text around the match; unverified, the PDF is the source of truth"`
}

// SyllabusEdition is one published official document.
type SyllabusEdition struct {
	Slug        string        `json:"slug" jsonschema:"identifier of this edition"`
	Title       string        `json:"title"`
	Family      string        `json:"family" jsonschema:"exam family"`
	Stage       string        `json:"stage,omitempty"`
	Edition     string        `json:"edition" jsonschema:"which examination this edition belongs to"`
	Kind        string        `json:"kind" jsonschema:"exam, reference or historical; a historical edition is not a current syllabus"`
	Summary     string        `json:"summary"`
	Subjects    []string      `json:"subjects,omitempty"`
	Publisher   string        `json:"publisher,omitempty"`
	PageCount   int           `json:"page_count"`
	URL         string        `json:"url" jsonschema:"the edition's reader on Chakri.site"`
	OriginalPDF string        `json:"original_pdf,omitempty" jsonschema:"the publisher's own document"`
	Hits        []SyllabusHit `json:"hits,omitempty" jsonschema:"where the query was found, best page first"`
	MatchedPages int          `json:"matched_pages,omitempty" jsonschema:"how many pages mention every word of the query"`
}

// SyllabusSearchResult is what search_syllabi answers.
type SyllabusSearchResult struct {
	Editions []SyllabusEdition `json:"editions"`
	Total    int               `json:"total" jsonschema:"how many editions matched, before the limit"`
	Note     string            `json:"note" jsonschema:"how far the answer can be trusted"`
}

// SyllabusReadInput is what get_syllabus reads.
type SyllabusReadInput struct {
	Slug string `json:"slug" jsonschema:"an edition's identifier, as a syllabus search result carries"`
	Page int    `json:"page,omitempty" jsonschema:"page number to read, from 1; the first page when omitted"`
}

// SyllabusPageResult is one page of one edition.
type SyllabusPageResult struct {
	SyllabusEdition
	Page      int    `json:"page" jsonschema:"the page returned"`
	Text      string `json:"text" jsonschema:"extracted text of the page; unverified and may misread Bangla fonts"`
	Truncated bool   `json:"truncated,omitempty" jsonschema:"the page text was cut to fit"`
	Quality   string `json:"quality,omitempty" jsonschema:"extraction diagnostic for this page"`
}

type syllabusCatalogEntry struct {
	Slug        string   `json:"slug"`
	Title       string   `json:"title"`
	Family      string   `json:"family"`
	Stage       string   `json:"stage"`
	Edition     string   `json:"edition"`
	Kind        string   `json:"kind"`
	Summary     string   `json:"summary"`
	Subjects    []string `json:"subjects"`
	Publisher   string   `json:"publisher"`
	PageCount   int      `json:"pageCount"`
	OriginalPDF string   `json:"originalPdfUrl"`
}

type syllabusPage struct {
	Page    int    `json:"page"`
	Text    string `json:"text"`
	Quality string `json:"quality"`
}

type syllabusIndex struct {
	editions []syllabusCatalogEntry
	pages    map[string][]syllabusPage
	// folded holds each page's text already normalised, so a search is a substring scan and
	// not a normalisation of 1.4 MB per request.
	folded map[string][]string
	meta   []string
}

var (
	syllabusOnce sync.Once
	syllabusData syllabusIndex
	syllabusErr  error
)

func loadSyllabi() (*syllabusIndex, error) {
	syllabusOnce.Do(func() {
		var catalog struct {
			Editions []syllabusCatalogEntry `json:"editions"`
		}
		raw, err := syllabusFS.ReadFile("syllabusdata/catalog.json")
		if err == nil {
			err = json.Unmarshal(raw, &catalog)
		}
		if err != nil {
			syllabusErr = fmt.Errorf("read syllabus catalog: %w", err)
			return
		}
		raw, err = syllabusFS.ReadFile("syllabusdata/pages.json")
		pages := map[string][]syllabusPage{}
		if err == nil {
			err = json.Unmarshal(raw, &pages)
		}
		if err != nil {
			syllabusErr = fmt.Errorf("read syllabus pages: %w", err)
			return
		}
		idx := syllabusIndex{editions: catalog.Editions, pages: pages, folded: map[string][]string{}}
		for _, e := range catalog.Editions {
			idx.meta = append(idx.meta, foldSyllabus(strings.Join(append([]string{e.Title, e.Family, e.Stage, e.Edition, e.Summary}, e.Subjects...), " ")))
			folded := make([]string, len(pages[e.Slug]))
			for i, p := range pages[e.Slug] {
				folded[i] = foldSyllabus(p.Text)
			}
			idx.folded[e.Slug] = folded
		}
		syllabusData = idx
	})
	return &syllabusData, syllabusErr
}

// bengaliSyllabusTerms maps what a Bangla speaker types to the catalogue's own wording, the
// same table the website's search applies (web/src/lib/syllabi.ts).
var bengaliSyllabusTerms = strings.NewReplacer(
	"বিসিএস", "bcs", "এনটিআরসিএ", "ntrca", "প্রিলিমিনারি", "preliminary", "লিখিত", "written",
	"প্রাথমিক", "primary", "শিক্ষক", "teacher", "কলেজ", "college", "স্কুল", "school",
	"বিশেষ", "special", "বিজেএস", "bjs", "বিচার", "judicial", "জজ", "judge",
	"গণিত", "mathematics", "ইংরেজি", "english", "বাংলা", "bangla",
)

// foldSyllabus lower-cases, folds Bengali digits and drops punctuation, so "50th BCS",
// "৫০তম বিসিএস" and "bcs (50)" meet.
func foldSyllabus(s string) string {
	s = strings.ToLower(norm.NFKC.String(s))
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= '০' && r <= '৯':
			b.WriteRune('0' + (r - '০'))
		case r == '.':
		case r == '(' || r == ')' || r == '[' || r == ']' || r == '–' || r == '—' || r == '-':
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func syllabusTerms(query string) []string {
	return strings.Fields(bengaliSyllabusTerms.Replace(foldSyllabus(query)))
}

func containsAll(text string, terms []string) bool {
	for _, t := range terms {
		if !strings.Contains(text, t) {
			return false
		}
	}
	return true
}

func syllabusEdition(e syllabusCatalogEntry, origin string) SyllabusEdition {
	return SyllabusEdition{
		Slug: e.Slug, Title: e.Title, Family: e.Family, Stage: e.Stage, Edition: e.Edition,
		Kind: e.Kind, Summary: e.Summary, Subjects: e.Subjects, Publisher: e.Publisher,
		PageCount: e.PageCount, URL: strings.TrimSuffix(origin, "/") + "/syllabi/" + e.Slug,
		OriginalPDF: e.OriginalPDF,
	}
}

// snippetAround cuts the original page text around the first place a term appears. The folded
// text is only used to find WHERE: its offsets differ from the original's, so the cut is made
// by searching the original for the same word case-insensitively and, failing that, from the
// start of the page.
func snippetAround(text string, terms []string) string {
	lower := strings.ToLower(text)
	at := 0
	for _, t := range terms {
		if i := strings.Index(lower, t); i >= 0 {
			at = i
			break
		}
	}
	start := at - syllabusSnippetLen/3
	if start < 0 {
		start = 0
	}
	for start > 0 && !utf8.RuneStart(text[start]) {
		start--
	}
	end := start + syllabusSnippetLen
	if end > len(text) {
		end = len(text)
	}
	for end < len(text) && !utf8.RuneStart(text[end]) {
		end++
	}
	return strings.Join(strings.Fields(text[start:end]), " ")
}

// SearchSyllabi answers search_syllabi. An edition matches when every word of the query is in
// its description or on one of its pages; editions are ordered by how many pages mention it.
func SearchSyllabi(in SyllabusSearchInput, origin string) (SyllabusSearchResult, error) {
	idx, err := loadSyllabi()
	if err != nil {
		return SyllabusSearchResult{}, err
	}
	terms := syllabusTerms(in.Query)
	limit := in.Limit
	if limit <= 0 {
		limit = syllabusDefaultHits
	}
	if limit > syllabusMaxHits {
		limit = syllabusMaxHits
	}
	family := strings.ToLower(strings.TrimSpace(in.Family))

	type scored struct {
		edition SyllabusEdition
		pages   int
		meta    bool
	}
	var found []scored
	for i, e := range idx.editions {
		if family != "" && strings.ToLower(e.Family) != family {
			continue
		}
		out := syllabusEdition(e, origin)
		if len(terms) == 0 {
			found = append(found, scored{edition: out})
			continue
		}
		meta := containsAll(idx.meta[i], terms)
		for n, folded := range idx.folded[e.Slug] {
			if !containsAll(folded, terms) {
				continue
			}
			out.MatchedPages++
			if len(out.Hits) < 3 {
				out.Hits = append(out.Hits, SyllabusHit{Page: n + 1, Snippet: snippetAround(idx.pages[e.Slug][n].Text, terms)})
			}
		}
		if meta || out.MatchedPages > 0 {
			found = append(found, scored{edition: out, pages: out.MatchedPages, meta: meta})
		}
	}
	sort.SliceStable(found, func(a, b int) bool {
		if found[a].meta != found[b].meta {
			return found[a].meta
		}
		return found[a].pages > found[b].pages
	})
	res := SyllabusSearchResult{
		Total: len(found),
		Note: "Official documents only; the original PDF and the latest recruitment notice take priority. " +
			"Extracted text is unverified. Bank, private-employer and most other exams have no syllabus here.",
	}
	for i, f := range found {
		if i >= limit {
			break
		}
		res.Editions = append(res.Editions, f.edition)
	}
	if res.Editions == nil {
		res.Editions = []SyllabusEdition{}
	}
	return res, nil
}

// ReadSyllabus answers get_syllabus.
func ReadSyllabus(in SyllabusReadInput, origin string) (SyllabusPageResult, error) {
	idx, err := loadSyllabi()
	if err != nil {
		return SyllabusPageResult{}, err
	}
	for _, e := range idx.editions {
		if e.Slug != in.Slug {
			continue
		}
		page := in.Page
		if page == 0 {
			page = 1
		}
		pages := idx.pages[e.Slug]
		if page < 1 || page > len(pages) {
			return SyllabusPageResult{}, NotFoundError{What: "page"}
		}
		text, truncated := pages[page-1].Text, false
		if utf8.RuneCountInString(text) > syllabusPageMaxChars {
			text, truncated = string([]rune(text)[:syllabusPageMaxChars]), true
		}
		return SyllabusPageResult{
			SyllabusEdition: syllabusEdition(e, origin), Page: page, Text: text,
			Truncated: truncated, Quality: pages[page-1].Quality,
		}, nil
	}
	return SyllabusPageResult{}, NotFoundError{What: "syllabus"}
}

// registerSyllabusTools adds the exam-syllabus reads. They touch no database: the library is
// a reviewed static publication, so they are the same on every surface and need no Reader.
func registerSyllabusTools(server *mcp.Server, origin, surface string) {
	AddObservedTool(server, surface, &mcp.Tool{
		Name:  toolSearchSyllabi,
		Title: "Search exam syllabi",
		Description: "Find official Bangladesh recruitment exam syllabi — BCS, non-cadre, NTRCA teacher " +
			"registration, primary teaching, judicial service — by exam, subject or any phrase inside " +
			"the documents, in English or Bangla. Returns each edition with where the phrase appears " +
			"and a link to the reader and the publisher's PDF. Covers official documents only.",
		Annotations: readOnly(),
	}, func(_ context.Context, _ *mcp.CallToolRequest, in SyllabusSearchInput) (*mcp.CallToolResult, SyllabusSearchResult, error) {
		return toolResult(SearchSyllabi(in, origin))
	})

	AddObservedTool(server, surface, &mcp.Tool{
		Name:  toolGetSyllabus,
		Title: "Read a syllabus page",
		Description: "Read one page of an official syllabus edition by the identifier a syllabus search " +
			"carries: the extracted text, the edition it belongs to and the publisher's own document.",
		Annotations: readOnly(),
	}, func(_ context.Context, _ *mcp.CallToolRequest, in SyllabusReadInput) (*mcp.CallToolResult, SyllabusPageResult, error) {
		return toolResult(ReadSyllabus(in, origin))
	})
}
