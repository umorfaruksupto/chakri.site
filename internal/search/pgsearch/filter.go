package pgsearch

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/strelov1/freehire/internal/dict/vocab"
	"github.com/strelov1/freehire/internal/search/search"
)

// The job-search handlers describe a filter in the Meilisearch filter language that
// internal/search/search builds (Eq, InStrings, IS EMPTY, ... joined by AND / OR / NOT and
// parentheses). This file reads that same language and emits SQL over the jobs table, so
// every handler keeps building its filter exactly as before while the answer comes from
// Postgres. Values never reach the SQL text: each literal becomes a bind parameter.

type kind int

const (
	kText  kind = iota // a text column or expression; "" means not stated
	kArray             // a text[] column or expression
	kBool
	kNum
)

// sectorExpr is the genre of a posting, derived from its source, or from the employer when it is a known publicly owned body (a public university whose own site was crawled). The lists is a fixed
// vocabulary of identifiers, so it is written into the expression rather than bound.
var sectorExpr = "(CASE WHEN j.source IN (" + quoteList(vocab.GovernmentSources) + ") OR j.company_slug IN (" + quoteList(vocab.GovernmentEmployers) + ") THEN '" + vocab.SectorGovernment + "' ELSE '" + vocab.SectorPrivate + "' END)"

func quoteList(values []string) string {
	quoted := make([]string, len(values))
	for i, v := range values {
		quoted[i] = "'" + strings.ReplaceAll(v, "'", "''") + "'"
	}
	return strings.Join(quoted, ", ")
}

// arrayCols are the jobs columns that hold text[] values.
var arrayCols = map[string]bool{
	"regions": true, "countries": true, "cities": true, "metros": true, "skills": true,
	"collections": true, "perks": true, "engagement": true, "clearance_levels": true,
}

// textCols are the plain text columns a filter or facet may name.
var textCols = map[string]bool{
	"source": true, "company_slug": true, "work_mode": true, "seniority": true, "category": true,
	"employment_type": true, "education_level": true, "english_level": true, "posting_language": true,
	"equity": true,
}

var boolCols = map[string]bool{
	"remote": true, "is_tech": true, "requires_clearance": true, "via_recruiter": true,
}

// enrichmentColumn names the jobs column that already holds the value the model-free
// derivation produces, so a facet on enrichment.<key> reads it before the model's guess.
var enrichmentColumn = map[string]string{
	"seniority": "seniority", "category": "category", "employment_type": "employment_type",
	"education_level": "education_level",
}

// enrichmentArrays are the enrichment keys that hold JSON arrays.
var enrichmentArrays = map[string]bool{"domains": true, "countries": true, "skills": true}

var enrichmentNums = map[string]bool{
	"salary_min": true, "salary_max": true, "experience_years_min": true,
}

var enrichmentBools = map[string]bool{"visa_sponsorship": true}

// attr resolves a document attribute to a SQL expression over the jobs alias j and its kind.
func attr(name string) (expr string, k kind, ok bool) {
	switch {
	case name == "sector":
		return sectorExpr, kText, true
	case name == "id":
		return "j.id", kNum, true
	case name == "posted_ts":
		return "extract(epoch from coalesce(j.posted_at, j.created_at))::bigint", kNum, true
	case name == "created_ts":
		return "extract(epoch from j.created_at)::bigint", kNum, true
	case name == "view_count":
		return "j.view_count", kNum, true
	case arrayCols[name]:
		return "j." + name, kArray, true
	case textCols[name]:
		return "j." + name, kText, true
	case boolCols[name]:
		return "j." + name, kBool, true
	case strings.HasPrefix(name, "enrichment."):
		key := strings.TrimPrefix(name, "enrichment.")
		if !isIdent(key) {
			return "", 0, false
		}
		switch {
		case enrichmentArrays[key]:
			return "ARRAY(SELECT jsonb_array_elements_text(coalesce(j.enrichment->'" + key + "', '[]'::jsonb)))", kArray, true
		case enrichmentNums[key]:
			return "(j.enrichment->>'" + key + "')::numeric", kNum, true
		case enrichmentBools[key]:
			return "(j.enrichment->>'" + key + "')::boolean", kBool, true
		}
		if col, ok := enrichmentColumn[key]; ok {
			return "coalesce(nullif(j." + col + ", ''), j.enrichment->>'" + key + "')", kText, true
		}
		return "(j.enrichment->>'" + key + "')", kText, true
	}
	return "", 0, false
}

func isIdent(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !(r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return false
		}
	}
	return true
}

// translate turns a filter value as the handlers build it (nil, string, []string,
// [][]string — AND of OR-groups) into a SQL boolean expression and its bind arguments,
// numbering placeholders from startArg+1.
func translate(filter any, startArg int) (sql string, args []any, err error) {
	var parts []string
	switch f := filter.(type) {
	case nil:
		return "TRUE", nil, nil
	case string:
		if strings.TrimSpace(f) == "" {
			return "TRUE", nil, nil
		}
		parts = []string{f}
	case []string:
		parts = []string{strings.Join(f, " OR ")}
	case [][]string:
		for _, g := range f {
			if len(g) > 0 {
				parts = append(parts, "("+strings.Join(g, " OR ")+")")
			}
		}
	case []any:
		for _, g := range f {
			s, a, e := translate(g, startArg+len(args))
			if e != nil {
				return "", nil, e
			}
			parts = append(parts, "("+s+")")
			args = append(args, a...)
		}
		if len(parts) == 0 {
			return "TRUE", nil, nil
		}
		return strings.Join(parts, " AND "), args, nil
	default:
		return "", nil, fmt.Errorf("unsupported filter type %T", filter)
	}
	if len(parts) == 0 {
		return "TRUE", nil, nil
	}
	p := &parser{toks: tokenize(strings.Join(parts, " AND ")), start: startArg}
	out, err := p.parseOr()
	if err != nil {
		return "", nil, err
	}
	if p.pos != len(p.toks) {
		return "", nil, fmt.Errorf("unexpected %q in filter", p.toks[p.pos].text)
	}
	return out, p.args, nil
}

type token struct {
	text string
	str  bool // a quoted string literal
}

func tokenize(s string) []token {
	var toks []token
	rs := []rune(s)
	for i := 0; i < len(rs); {
		r := rs[i]
		switch {
		case unicode.IsSpace(r):
			i++
		case r == '"':
			var b strings.Builder
			i++
			for i < len(rs) && rs[i] != '"' {
				if rs[i] == '\\' && i+1 < len(rs) {
					i++
				}
				b.WriteRune(rs[i])
				i++
			}
			i++ // closing quote
			toks = append(toks, token{text: b.String(), str: true})
		case r == '(' || r == ')' || r == '[' || r == ']' || r == ',':
			toks = append(toks, token{text: string(r)})
			i++
		case r == '!' || r == '>' || r == '<' || r == '=':
			j := i + 1
			if j < len(rs) && rs[j] == '=' {
				j++
			}
			toks = append(toks, token{text: string(rs[i:j])})
			i = j
		default:
			j := i
			for j < len(rs) && !unicode.IsSpace(rs[j]) && !strings.ContainsRune("()[],!<>=\"", rs[j]) {
				j++
			}
			toks = append(toks, token{text: string(rs[i:j])})
			i = j
		}
	}
	return toks
}

type parser struct {
	toks  []token
	pos   int
	start int
	args  []any
}

func (p *parser) peek() *token {
	if p.pos < len(p.toks) {
		return &p.toks[p.pos]
	}
	return nil
}

func (p *parser) isKeyword(words ...string) bool {
	for i, w := range words {
		if p.pos+i >= len(p.toks) {
			return false
		}
		t := p.toks[p.pos+i]
		if t.str || !strings.EqualFold(t.text, w) {
			return false
		}
	}
	return true
}

func (p *parser) bind(v any) string {
	p.args = append(p.args, v)
	return "$" + strconv.Itoa(p.start+len(p.args))
}

func (p *parser) parseOr() (string, error) {
	left, err := p.parseAnd()
	if err != nil {
		return "", err
	}
	for p.isKeyword("OR") {
		p.pos++
		right, err := p.parseAnd()
		if err != nil {
			return "", err
		}
		left = "(" + left + " OR " + right + ")"
	}
	return left, nil
}

func (p *parser) parseAnd() (string, error) {
	left, err := p.parseUnary()
	if err != nil {
		return "", err
	}
	for p.isKeyword("AND") {
		p.pos++
		right, err := p.parseUnary()
		if err != nil {
			return "", err
		}
		left = "(" + left + " AND " + right + ")"
	}
	return left, nil
}

func (p *parser) parseUnary() (string, error) {
	t := p.peek()
	if t == nil {
		return "", fmt.Errorf("filter ends early")
	}
	if !t.str && strings.EqualFold(t.text, "NOT") {
		p.pos++
		inner, err := p.parseUnary()
		if err != nil {
			return "", err
		}
		return "(NOT " + inner + ")", nil
	}
	if !t.str && t.text == "(" {
		p.pos++
		inner, err := p.parseOr()
		if err != nil {
			return "", err
		}
		if c := p.peek(); c == nil || c.text != ")" {
			return "", fmt.Errorf("unclosed parenthesis in filter")
		}
		p.pos++
		return inner, nil
	}
	return p.parseAtom()
}

func (p *parser) parseAtom() (string, error) {
	name := p.toks[p.pos].text
	p.pos++
	expr, k, known := attr(name)
	if !known {
		// An attribute the Postgres store has no column for. Dropping the condition
		// widens the answer rather than failing the page; the catalogue is still correct
		// for every attribute listed above.
		if err := p.skipAtom(); err != nil {
			return "", err
		}
		return "TRUE", nil
	}
	switch {
	case p.isKeyword("IS", "NOT", "EMPTY"):
		p.pos += 3
		return nonEmpty(expr, k), nil
	case p.isKeyword("IS", "EMPTY"):
		p.pos += 2
		return isEmpty(expr, k), nil
	case p.isKeyword("NOT", "EXISTS"):
		p.pos += 2
		return isEmpty(expr, k), nil
	case p.isKeyword("EXISTS"):
		p.pos++
		return nonEmpty(expr, k), nil
	case p.isKeyword("NOT", "IN"):
		p.pos += 2
		list, err := p.parseList()
		if err != nil {
			return "", err
		}
		return "(NOT " + p.membership(expr, k, list) + ")", nil
	case p.isKeyword("IN"):
		p.pos++
		list, err := p.parseList()
		if err != nil {
			return "", err
		}
		return p.membership(expr, k, list), nil
	}
	op := p.peek()
	if op == nil {
		return "", fmt.Errorf("attribute %q has no operator", name)
	}
	p.pos++
	val, err := p.parseValue()
	if err != nil {
		return "", err
	}
	return p.compare(name, expr, k, op.text, val)
}

// skipAtom consumes one condition whose attribute is unknown.
func (p *parser) skipAtom() error {
	switch {
	case p.isKeyword("IS", "NOT", "EMPTY"):
		p.pos += 3
	case p.isKeyword("IS", "EMPTY"), p.isKeyword("NOT", "EXISTS"):
		p.pos += 2
	case p.isKeyword("EXISTS"):
		p.pos++
	case p.isKeyword("NOT", "IN"):
		p.pos += 2
		_, err := p.parseList()
		return err
	case p.isKeyword("IN"):
		p.pos++
		_, err := p.parseList()
		return err
	default:
		if p.peek() == nil {
			return fmt.Errorf("filter ends early")
		}
		p.pos++
		_, err := p.parseValue()
		return err
	}
	return nil
}

type value struct {
	s     string
	isStr bool
}

func (p *parser) parseValue() (value, error) {
	t := p.peek()
	if t == nil {
		return value{}, fmt.Errorf("filter value missing")
	}
	p.pos++
	return value{s: t.text, isStr: t.str}, nil
}

func (p *parser) parseList() ([]value, error) {
	if t := p.peek(); t == nil || t.text != "[" {
		return nil, fmt.Errorf("expected [ after IN")
	}
	p.pos++
	var out []value
	for {
		t := p.peek()
		if t == nil {
			return nil, fmt.Errorf("unclosed list in filter")
		}
		if !t.str && t.text == "]" {
			p.pos++
			return out, nil
		}
		if !t.str && t.text == "," {
			p.pos++
			continue
		}
		v, err := p.parseValue()
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
}

func isEmpty(expr string, k kind) string {
	switch k {
	case kArray:
		return "(coalesce(cardinality(" + expr + "), 0) = 0)"
	case kText:
		return "(coalesce(" + expr + ", '') = '')"
	}
	return "(" + expr + " IS NULL)"
}

func nonEmpty(expr string, k kind) string {
	switch k {
	case kArray:
		return "(coalesce(cardinality(" + expr + "), 0) > 0)"
	case kText:
		return "(coalesce(" + expr + ", '') <> '')"
	}
	return "(" + expr + " IS NOT NULL)"
}

func (p *parser) membership(expr string, k kind, list []value) string {
	if k == kNum {
		ids := make([]int64, 0, len(list))
		for _, v := range list {
			if n, err := strconv.ParseInt(v.s, 10, 64); err == nil {
				ids = append(ids, n)
			}
		}
		return "(" + expr + " = ANY(" + p.bind(ids) + "::bigint[]))"
	}
	strs := make([]string, len(list))
	for i, v := range list {
		strs[i] = v.s
	}
	if k == kArray {
		return "(" + expr + " && " + p.bind(strs) + "::text[])"
	}
	return "(" + expr + " = ANY(" + p.bind(strs) + "::text[]))"
}

func (p *parser) compare(name, expr string, k kind, op string, v value) (string, error) {
	switch k {
	case kArray:
		switch op {
		case "=":
			return "(" + p.bind(v.s) + " = ANY(" + expr + "))", nil
		case "!=":
			return "(NOT (" + p.bind(v.s) + " = ANY(" + expr + ")))", nil
		}
	case kText:
		switch op {
		case "=":
			return "(" + expr + " = " + p.bind(v.s) + ")", nil
		case "!=":
			return "(coalesce(" + expr + ", '') <> " + p.bind(v.s) + ")", nil
		}
	case kBool:
		want := strings.EqualFold(v.s, "true")
		switch op {
		case "=":
			if want {
				return "(coalesce(" + expr + ", false))", nil
			}
			return "(NOT coalesce(" + expr + ", false))", nil
		case "!=":
			if want {
				return "(NOT coalesce(" + expr + ", false))", nil
			}
			return "(coalesce(" + expr + ", false))", nil
		}
	case kNum:
		n, err := strconv.ParseFloat(v.s, 64)
		if err != nil {
			return "", fmt.Errorf("%s compares with a number, got %q", name, v.s)
		}
		switch op {
		case "=", "!=", ">", "<", ">=", "<=":
			sqlOp := op
			if op == "!=" {
				sqlOp = "<>"
			}
			return "(" + expr + " " + sqlOp + " " + p.bind(n) + "::numeric)", nil
		}
	}
	return "", fmt.Errorf("operator %q is not supported on %s", op, name)
}

// badQuery marks a filter the store could not read as the caller's mistake, so handlers
// answer 400 instead of reporting a fault.
func badQuery(err error) error {
	return fmt.Errorf("%w: %v", search.ErrBadQuery, err)
}
