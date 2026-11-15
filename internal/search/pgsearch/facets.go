package pgsearch

import (
	"context"
	"fmt"

	"github.com/strelov1/freehire/internal/search/search"
)

// facetValueCap bounds how many values one facet reports, as the search engine's own
// facet limit did.
const facetValueCap = 1000

// FacetCounts reports, per requested attribute, how many matching jobs carry each value,
// plus the numeric range of numeric attributes and the matching total.
func (s *Searcher) FacetCounts(ctx context.Context, p search.FacetParams) (search.FacetResult, error) {
	cond, args, err := where(p.Query, p.Filter)
	if err != nil {
		return search.FacetResult{}, err
	}
	res := search.FacetResult{
		Facets: make(map[string]map[string]int64, len(p.Facets)),
		Stats:  map[string]search.FacetStat{},
	}
	countSQL := "SELECT count(*) FROM (SELECT 1 FROM jobs j WHERE " + cond + " LIMIT " + fmt.Sprint(totalCap) + ") t"
	if err := s.pool.QueryRow(ctx, countSQL, args...).Scan(&res.Total); err != nil {
		return search.FacetResult{}, queryErr(ctx, "facet total", err)
	}
	for _, name := range p.Facets {
		expr, k, ok := attr(name)
		if !ok {
			continue
		}
		switch k {
		case kNum:
			var lo, hi *float64
			q := "SELECT min(" + expr + "), max(" + expr + ") FROM jobs j WHERE " + cond
			if err := s.pool.QueryRow(ctx, q, args...).Scan(&lo, &hi); err != nil {
				return search.FacetResult{}, queryErr(ctx, "facet stats "+name, err)
			}
			if lo != nil && hi != nil {
				res.Stats[name] = search.FacetStat{Min: *lo, Max: *hi}
			}
			continue
		case kArray:
			q := "SELECT v, count(*) FROM jobs j CROSS JOIN LATERAL unnest(" + expr + ") v WHERE " + cond +
				" AND v <> '' GROUP BY v ORDER BY 2 DESC, 1 LIMIT " + fmt.Sprint(facetValueCap)
			if err := s.collect(ctx, res, name, q, args); err != nil {
				return search.FacetResult{}, err
			}
		default:
			val := expr
			if k == kBool {
				val = "(" + expr + ")::text"
			}
			q := "SELECT " + val + " AS v, count(*) FROM jobs j WHERE " + cond + " AND coalesce(" + val + ", '') <> '' " +
				"GROUP BY 1 ORDER BY 2 DESC, 1 LIMIT " + fmt.Sprint(facetValueCap)
			if err := s.collect(ctx, res, name, q, args); err != nil {
				return search.FacetResult{}, err
			}
		}
	}
	return res, nil
}

func (s *Searcher) collect(ctx context.Context, res search.FacetResult, name, q string, args []any) error {
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return queryErr(ctx, "facet "+name, err)
	}
	defer rows.Close()
	counts := map[string]int64{}
	for rows.Next() {
		var v string
		var n int64
		if err := rows.Scan(&v, &n); err != nil {
			return queryErr(ctx, "facet "+name, err)
		}
		counts[v] = n
	}
	if err := rows.Err(); err != nil {
		return queryErr(ctx, "facet "+name, err)
	}
	res.Facets[name] = counts
	return nil
}

// DisjunctiveFacetCounts counts each facet under its own filter, so choosing a value in
// one facet does not hide its siblings, and reports the total under the full filter.
func (s *Searcher) DisjunctiveFacetCounts(ctx context.Context, query string, reqs []search.FacetReq, totalFilter any) (search.FacetResult, error) {
	out, err := s.FacetCounts(ctx, search.FacetParams{Query: query, Filter: totalFilter})
	if err != nil {
		return search.FacetResult{}, err
	}
	for _, r := range reqs {
		one, err := s.FacetCounts(ctx, search.FacetParams{Query: query, Filter: r.Filter, Facets: []string{r.Attr}})
		if err != nil {
			return search.FacetResult{}, err
		}
		if v, ok := one.Facets[r.Attr]; ok {
			out.Facets[r.Attr] = v
		}
		if st, ok := one.Stats[r.Attr]; ok {
			out.Stats[r.Attr] = st
		}
	}
	return out, nil
}

// DistinctCount is the exact number of distinct values of attr among the matching jobs.
func (s *Searcher) DistinctCount(ctx context.Context, query string, filter any, name string) (int64, error) {
	expr, k, ok := attr(name)
	if !ok {
		return 0, badQuery(fmt.Errorf("unknown attribute %q", name))
	}
	cond, args, err := where(query, filter)
	if err != nil {
		return 0, err
	}
	var q string
	if k == kArray {
		q = "SELECT count(DISTINCT v) FROM jobs j CROSS JOIN LATERAL unnest(" + expr + ") v WHERE " + cond + " AND v <> ''"
	} else {
		q = "SELECT count(DISTINCT " + expr + ") FROM jobs j WHERE " + cond + " AND " + expr + " IS NOT NULL"
	}
	var n int64
	if err := s.pool.QueryRow(ctx, q, args...).Scan(&n); err != nil {
		return 0, queryErr(ctx, "distinct "+name, err)
	}
	return n, nil
}
