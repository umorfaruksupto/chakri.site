package pgsearch

import (
	"context"
	"time"

	"github.com/strelov1/freehire/internal/search/search"
)

// The sitemaps page the same catalogue the search shows: open, canonical, public
// postings, and companies that still have an open posting.

func (s *Searcher) sitemapPage(ctx context.Context, q string, args ...any) ([]search.SitemapDocument, error) {
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, queryErr(ctx, "sitemap page", err)
	}
	defer rows.Close()
	var out []search.SitemapDocument
	for rows.Next() {
		var slug string
		var at *time.Time
		if err := rows.Scan(&slug, &at); err != nil {
			return nil, queryErr(ctx, "sitemap page", err)
		}
		d := search.SitemapDocument{Slug: slug}
		if at != nil {
			d.UpdatedAt = *at
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Searcher) count(ctx context.Context, q string) (int64, error) {
	var n int64
	if err := s.pool.QueryRow(ctx, q).Scan(&n); err != nil {
		return 0, queryErr(ctx, "sitemap count", err)
	}
	return n, nil
}

// ListSitemapPage returns one offset-addressed page of job slugs in a stable order, and
// the total number of jobs the sitemap covers.
func (s *Searcher) ListSitemapPage(ctx context.Context, offset, limit int) ([]search.SitemapDocument, int64, error) {
	docs, err := s.sitemapPage(ctx,
		"SELECT j.public_slug, j.updated_at FROM jobs j WHERE "+base+" ORDER BY j.id LIMIT $1 OFFSET $2", limit, offset)
	if err != nil {
		return nil, 0, err
	}
	total, err := s.CountSitemapDocuments(ctx)
	return docs, total, err
}

// CountSitemapDocuments is the number of jobs the job sitemap covers.
func (s *Searcher) CountSitemapDocuments(ctx context.Context) (int64, error) {
	return s.count(ctx, "SELECT count(*) FROM jobs j WHERE "+base)
}

// ListFreshSitemapPage returns one page of job slugs, newest first.
func (s *Searcher) ListFreshSitemapPage(ctx context.Context, offset, limit int) ([]search.SitemapDocument, error) {
	return s.sitemapPage(ctx,
		"SELECT j.public_slug, j.updated_at FROM jobs j WHERE "+base+" ORDER BY j.created_at DESC, j.id DESC LIMIT $1 OFFSET $2", limit, offset)
}

// ListCompanySitemapPage returns one page of company slugs that still have open jobs,
// and the total number of such companies.
func (s *Searcher) ListCompanySitemapPage(ctx context.Context, offset, limit int) ([]search.SitemapDocument, int64, error) {
	docs, err := s.sitemapPage(ctx,
		"SELECT c.slug, c.updated_at FROM companies c WHERE c.job_count > 0 ORDER BY c.slug LIMIT $1 OFFSET $2", limit, offset)
	if err != nil {
		return nil, 0, err
	}
	total, err := s.CountCompanySitemapDocuments(ctx)
	return docs, total, err
}

// CountCompanySitemapDocuments is the number of companies the company sitemap covers.
func (s *Searcher) CountCompanySitemapDocuments(ctx context.Context) (int64, error) {
	return s.count(ctx, "SELECT count(*) FROM companies c WHERE c.job_count > 0")
}
