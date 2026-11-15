package search

import (
	"errors"
	"time"
)

// SearchParams describes one job search: the free-text query, a filter built with the
// helpers in filter.go (or FilterFromValues), a sort directive and a page. The Postgres
// store in internal/search/pgsearch answers it.
type SearchParams struct {
	// LiteralQuery treats stored text as words, without the user-query syntax. Similar
	// jobs pass an employer's title.
	LiteralQuery bool
	// PhraseQuery asks for Query's words adjacent and in order.
	PhraseQuery bool
	Query       string
	Filter      any
	Sort        []string
	Limit       int
	Offset      int
	// Vector, SemanticVector and ScoreThreshold name rankings by meaning. The Postgres
	// store has no vector index, so it answers them as an ordinary search.
	Vector         []float32
	SemanticVector []float32
	ScoreThreshold float64
	// QFields restricts Query matching to these attributes; the Postgres store searches
	// them all.
	QFields []string
}

// SearchResult holds the matched documents and the number of matches.
type SearchResult struct {
	Hits  []JobDocument
	Total int64
	// TotalIsLowerBound marks a total that is "at least this many" rather than the whole
	// match.
	TotalIsLowerBound bool
}

// ErrBadQuery marks a search request the store rejected as malformed — a 400, e.g. an
// unparseable filter value passed through from client input. It is a client mistake,
// not a fault, so handlers map it to 400 and do not report it. Callers match it with
// errors.Is.
var ErrBadQuery = errors.New("bad query")

// FacetParams is a facet-distribution request: the count of matching jobs per facet
// value (and numeric min/max) under a filter.
type FacetParams struct {
	Query  string
	Filter any
	Facets []string
}

// FacetResult holds the facet distribution and stats for a FacetCounts request, plus the
// matching total. Companies is the exact number of distinct company_slug values under the
// same filter — set only when a caller asked for it, nil otherwise. It lives here so a
// cached facet result carries it.
type FacetResult struct {
	Total     int64
	Facets    map[string]map[string]int64 // attr → value → count
	Stats     map[string]FacetStat        // attr → {min,max}
	Companies *int64
}

// FacetStat is the numeric range of a facet over the matched set (e.g. salary min/max).
type FacetStat struct {
	Min float64 `json:"min"`
	Max float64 `json:"max"`
}

// FacetReq asks for one facet's distribution under its own filter.
type FacetReq struct {
	Attr   string
	Filter any
}

// CurrentEmbedderModel names the model whose embeddings job_semantic_chunks holds; the
// embedding-progress report compares it with the stamp each posting carries.
func CurrentEmbedderModel() string { return embedderModel }

const embedderModel = "intfloat/multilingual-e5-base-chunked-v1"

// SitemapDocument is the slim projection a sitemap URL needs — the slug the page is
// addressed by and a lastmod.
type SitemapDocument struct {
	Slug      string
	UpdatedAt time.Time
}
