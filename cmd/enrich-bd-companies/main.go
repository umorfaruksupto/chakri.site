// Command enrich-bd-companies fills in what the Bangladesh crawl leaves blank on a company:
// its website (taken from where its own postings and career-page board live, never guessed),
// its country, whether it is a government body or a private employer, and, when LLM_* is set,
// a one-sentence tagline.
//
//	enrich-bd-companies [--apply] [--domains-out web/src/lib/data/companyDomains.json]
//
// Reports by default; --apply writes. The website is what the logo is drawn from, so a company
// with a trustworthy host gets its own logo and one without keeps its monogram rather than a
// guessed brand. --domains-out merges every known company website into the name-to-domain map
// web/src/lib/logo.ts looks logos up in (existing entries win, so a curated domain is never
// overwritten). Needs DATABASE_URL; the tagline pass additionally needs LLM_* and is bounded by
// COMPANY_TAGLINE_MAX per run, and only when that variable is set.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/strelov1/freehire/internal/dict/normalize"
	"github.com/strelov1/freehire/internal/dict/vocab"
	"github.com/strelov1/freehire/internal/platform/config"
	"github.com/strelov1/freehire/internal/platform/llm"
	"github.com/strelov1/freehire/internal/platform/worker"
)

func main() { worker.Main(run) }

type company struct {
	slug, name, website, tagline string
	urls, titles, sources        []string
}

func run() int {
	apply := flag.Bool("apply", false, "write the results")
	domainsOut := flag.String("domains-out", "", "merge known websites into this name-to-domain JSON file")
	flag.Parse()

	ctx, _, pool, cleanup, err := worker.Bootstrap(context.Background())
	if err != nil {
		log.Printf("database: %v", err)
		return 1
	}
	defer cleanup()

	companies, err := load(ctx, pool)
	if err != nil {
		log.Printf("load: %v", err)
		return 1
	}
	boardHosts, err := loadBoardHosts(ctx, pool)
	if err != nil {
		log.Printf("boards: %v", err)
		return 1
	}

	filled := 0
	for _, c := range companies {
		if c.website == "" {
			c.website = boardHosts[c.slug]
		}
		if c.website == "" {
			c.website = mostCommonHost(c.urls)
		}
		sector := sectorOf(c.sources)
		if c.website != "" {
			filled++
		}
		log.Printf("%-50s %-10s %s", trim(c.name, 50), sector, c.website)
		if !*apply {
			continue
		}
		if _, err := pool.Exec(ctx, `
UPDATE companies
SET company_info = company_info
        || jsonb_build_object('sector', $2::text)
        || CASE WHEN $3::text <> '' AND coalesce(company_info->>'website','') = ''
                THEN jsonb_build_object('website', $3::text) ELSE '{}'::jsonb END,
    hq_country = COALESCE(NULLIF(hq_country, ''), 'BD'),
    company_info_at = now(),
    updated_at = now()
WHERE slug = $1`, c.slug, sector, c.website); err != nil {
			log.Printf("update %s: %v", c.slug, err)
		}
	}
	log.Printf("companies=%d with_website=%d apply=%v", len(companies), filled, *apply)

	// Opt-in: a model asked about an employer it knows nothing about answers with filler
	// ("X is a company in Bangladesh"), so taglines are only written on a run that asks for them.
	if os.Getenv("COMPANY_TAGLINE_MAX") != "" {
		taglineMax, err := worker.EnvInt64("COMPANY_TAGLINE_MAX", 0)
		if err != nil {
			log.Printf("config: %v", err)
			return 1
		}
		writeTaglines(ctx, pool, companies, int(taglineMax), *apply)
	}

	if *domainsOut != "" {
		if err := mergeDomains(*domainsOut, companies); err != nil {
			log.Printf("domains: %v", err)
			return 1
		}
	}
	return 0
}

func load(ctx context.Context, pool *pgxpool.Pool) ([]*company, error) {
	rows, err := pool.Query(ctx, `
SELECT slug, name, coalesce(company_info->>'website',''), coalesce(tagline,'')
FROM companies WHERE job_count > 0 ORDER BY slug`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	bySlug := map[string]*company{}
	var out []*company
	for rows.Next() {
		c := &company{}
		if err := rows.Scan(&c.slug, &c.name, &c.website, &c.tagline); err != nil {
			return nil, err
		}
		bySlug[c.slug] = c
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	jr, err := pool.Query(ctx, `
SELECT company_slug, source, url, title FROM jobs
WHERE closed_at IS NULL AND duplicate_of IS NULL AND NOT is_private AND company_slug <> ''`)
	if err != nil {
		return nil, err
	}
	defer jr.Close()
	for jr.Next() {
		var slug, source, url, title string
		if err := jr.Scan(&slug, &source, &url, &title); err != nil {
			return nil, err
		}
		if c := bySlug[slug]; c != nil {
			c.urls = append(c.urls, url)
			c.sources = append(c.sources, source)
			if len(c.titles) < 6 {
				c.titles = append(c.titles, title)
			}
		}
	}
	return out, jr.Err()
}

// loadBoardHosts maps company slug to the host of its own career-page board, the most direct
// statement of where an employer lives.
func loadBoardHosts(ctx context.Context, pool *pgxpool.Pool) (map[string]string, error) {
	rows, err := pool.Query(ctx, `SELECT company, coalesce(url,'') FROM boards WHERE status IN ('pending','active') AND coalesce(url,'') <> ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var name, url string
		if err := rows.Scan(&name, &url); err != nil {
			return nil, err
		}
		if h := employerHost(url); h != "" {
			out[normalize.Slug(name)] = h
			out[normalize.CompanySlug(name)] = h
		}
	}
	return out, rows.Err()
}

func sectorOf(sources []string) string {
	gov := map[string]bool{}
	for _, s := range vocab.GovernmentSources {
		gov[s] = true
	}
	for _, s := range sources {
		if gov[s] {
			return vocab.SectorGovernment
		}
	}
	return vocab.SectorPrivate
}

const taglineSystem = `You write one factual sentence (at most 120 characters, English) saying what an organisation in Bangladesh is or does.
Use ONLY what the name, its website host and its job titles make clear. If that is not enough to say what it does, answer {"tagline": null}.
Never invent facts, figures, founding years or rankings. Answer JSON: {"tagline": string|null}.`

func writeTaglines(ctx context.Context, pool *pgxpool.Pool, companies []*company, max int, apply bool) {
	lcfg := config.LoadLLM()
	if lcfg.Require() != nil {
		log.Printf("LLM_* not configured: taglines skipped")
		return
	}
	model, flush, err := llm.NewClient(lcfg.Settings(lcfg.Model), "company-tagline")
	if err != nil {
		log.Printf("llm: %v", err)
		return
	}
	defer flush()
	model = model.As("", nil, llm.Feature("company-tagline"))

	done := 0
	for _, c := range companies {
		if done >= max || ctx.Err() != nil {
			break
		}
		if c.tagline != "" {
			continue
		}
		prompt := fmt.Sprintf("Name: %s\nWebsite: %s\nJob titles: %s", c.name, c.website, strings.Join(c.titles, "; "))
		raw, err := model.GenerateJSON(ctx, taglineSystem, prompt)
		done++
		if err != nil {
			log.Printf("tagline %s: %v", c.slug, err)
			time.Sleep(10 * time.Second)
			continue
		}
		var out struct {
			Tagline *string `json:"tagline"`
		}
		if json.Unmarshal([]byte(llm.StripJSONFence(raw)), &out) != nil || out.Tagline == nil {
			continue
		}
		t := strings.TrimSpace(*out.Tagline)
		if t == "" || len([]rune(t)) > 160 {
			continue
		}
		log.Printf("tagline %-40s %s", trim(c.name, 40), t)
		if apply {
			if _, err := pool.Exec(ctx, `UPDATE companies SET tagline = $2, updated_at = now() WHERE slug = $1 AND coalesce(tagline,'') = ''`, c.slug, t); err != nil {
				log.Printf("tagline update %s: %v", c.slug, err)
			}
		}
		time.Sleep(6 * time.Second) // stay under a free Gemini key's per-minute limit
	}
}

// mergeDomains adds every company website to the logo map, keeping entries already there.
func mergeDomains(path string, companies []*company) error {
	known := map[string]string{}
	if b, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(b, &known); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	added := 0
	for _, c := range companies {
		key := nameKey(c.name)
		if key == "" || c.website == "" {
			continue
		}
		if _, ok := known[key]; !ok {
			known[key] = c.website
			added++
		}
	}
	keys := make([]string, 0, len(known))
	for k := range known {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var sb strings.Builder
	sb.WriteString("{\n")
	for i, k := range keys {
		kb, _ := json.Marshal(k)
		vb, _ := json.Marshal(known[k])
		sb.WriteString("  " + string(kb) + ": " + string(vb))
		if i < len(keys)-1 {
			sb.WriteString(",")
		}
		sb.WriteString("\n")
	}
	sb.WriteString("}\n")
	log.Printf("domains: %d added, %d total", added, len(known))
	return os.WriteFile(path, []byte(sb.String()), 0o644)
}

func trim(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
