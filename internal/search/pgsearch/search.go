// Package pgsearch answers the job search from Postgres alone. It exists so the site needs
// no separate search engine: the handlers describe a search with search.SearchParams and a
// Meilisearch-style filter, and this package runs it as SQL over the jobs table.
//
// It covers the filters, sorts and facet counts the site's pages use. Ranking is plain
// (title matches first, then newest) and the semantic and skill-vector rankings are not
// offered here — those parameters are accepted and treated as an ordinary search.
package pgsearch

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/strelov1/freehire/internal/job/jobview"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/search/search"
)

// base is what every search ranges over: open, canonical, public postings — the same
// predicate the plain /jobs list applies, so the two always agree on the catalogue.
const base = "j.closed_at IS NULL AND j.duplicate_of IS NULL AND NOT j.is_private"

// totalCap bounds how far the total is counted; a count past it reads as the cap.
const totalCap = 100000

// searchable is the text a query word must appear in.
const searchable = "(coalesce(j.title,'') || ' ' || coalesce(j.company,'') || ' ' || coalesce(j.location,'') || ' ' || " +
	"coalesce(array_to_string(j.skills, ' '), '') || ' ' || coalesce(left(j.description, 20000), ''))"

// Searcher is the Postgres-backed job search.
type Searcher struct {
	pool    *pgxpool.Pool
	queries *db.Queries
}

// New returns a Searcher over the pool.
func New(pool *pgxpool.Pool) *Searcher {
	return &Searcher{pool: pool, queries: db.New(pool)}
}

// textClause turns a free-text query into a SQL condition over the searchable text. Every
// plain word must appear; a word with a leading "-" must not. Quotes, an uppercase OR and
// a "title:" prefix are read as ordinary words.
func textClause(query string, startArg int) (sql string, args []any) {
	var conds []string
	for _, w := range strings.Fields(query) {
		w = strings.Trim(w, `"`)
		w = strings.TrimPrefix(w, "title:")
		if w == "" || w == "OR" {
			continue
		}
		negate := strings.HasPrefix(w, "-") && len(w) > 1
		w = strings.TrimPrefix(w, "-")
		args = append(args, "%"+escapeLike(strings.ToLower(w))+"%")
		cond := "lower" + searchable + " LIKE $" + fmt.Sprint(startArg+len(args))
		if negate {
			cond = "NOT (" + cond + ")"
		}
		conds = append(conds, cond)
	}
	if len(conds) == 0 {
		return "TRUE", nil
	}
	return strings.Join(conds, " AND "), args
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// where assembles the full WHERE condition and its arguments.
func where(query string, filter any) (string, []any, error) {
	fsql, fargs, err := translate(filter, 0)
	if err != nil {
		return "", nil, badQuery(err)
	}
	tsql, targs := textClause(query, len(fargs))
	return base + " AND " + fsql + " AND " + tsql, append(fargs, targs...), nil
}

// order maps the first sort directive to an ORDER BY; no directive means title matches
// first for a text query, then newest.
func order(sort []string, query string) string {
	key := ""
	if len(sort) > 0 {
		key = sort[0]
	}
	attr, dir, _ := strings.Cut(key, ":")
	direction := "DESC"
	if strings.EqualFold(dir, "asc") {
		direction = "ASC"
	}
	var primary string
	switch attr {
	case "posted_ts", "posted_at":
		primary = "coalesce(j.posted_at, j.created_at) " + direction
	case "created_ts", "created_at":
		primary = "j.created_at " + direction
	case "view_count":
		primary = "j.view_count " + direction
	}
	if primary != "" {
		return primary + ", j.id DESC"
	}
	return "j.created_at DESC, j.id DESC"
}

// Search runs one job search.
func (s *Searcher) Search(ctx context.Context, p search.SearchParams) (search.SearchResult, error) {
	cond, args, err := where(p.Query, p.Filter)
	if err != nil {
		return search.SearchResult{}, err
	}
	limit, offset := p.Limit, p.Offset
	if limit <= 0 {
		limit = 20
	}

	var total int64
	countSQL := "SELECT count(*) FROM (SELECT 1 FROM jobs j WHERE " + cond + " LIMIT " + fmt.Sprint(totalCap) + ") t"
	if err := s.pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return search.SearchResult{}, queryErr(ctx, "count", err)
	}

	idSQL := "SELECT j.id FROM jobs j WHERE " + cond + " ORDER BY " + order(p.Sort, p.Query) +
		" LIMIT " + fmt.Sprint(limit) + " OFFSET " + fmt.Sprint(offset)
	rows, err := s.pool.Query(ctx, idSQL, args...)
	if err != nil {
		return search.SearchResult{}, queryErr(ctx, "query", err)
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return search.SearchResult{}, queryErr(ctx, "scan", err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return search.SearchResult{}, queryErr(ctx, "query", err)
	}
	if len(ids) == 0 {
		return search.SearchResult{Total: total}, nil
	}

	jobs, err := s.queries.GetJobsByIDs(ctx, ids)
	if err != nil {
		return search.SearchResult{}, queryErr(ctx, "load", err)
	}
	byID := make(map[int64]db.Job, len(jobs))
	for _, j := range jobs {
		byID[j.ID] = j
	}
	hits := make([]search.JobDocument, 0, len(ids))
	for _, id := range ids {
		row, ok := byID[id]
		if !ok {
			continue
		}
		view, err := jobview.FromRow(row)
		if err != nil {
			return search.SearchResult{}, fmt.Errorf("pgsearch: project job %d: %w", id, err)
		}
		// A list row never shows the whole posting; the detail endpoint serves it in full.
		// Shipping it here made the homepage payload ~800 KB.
		view.Description = truncateRunes(view.Description, listDescriptionRunes)
		view.DescriptionStructured = nil
		hits = append(hits, search.JobDocument{ID: id, Job: view})
	}
	return search.SearchResult{Hits: hits, Total: total}, nil
}

// listDescriptionRunes caps the description carried by a search hit.
const listDescriptionRunes = 600

func truncateRunes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// queryErr keeps a cancelled request recognisable to its callers.
func queryErr(ctx context.Context, op string, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("pgsearch: %s: %w", op, ctxErr)
	}
	return fmt.Errorf("pgsearch: %s: %w", op, err)
}
