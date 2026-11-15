// Package descstructure restructures a scraped job description into headed sections a
// person can read, without changing what it says. The model is a typesetter here, not an
// author: every fact it emits must already be in the posting, which Validate checks
// mechanically rather than trusting the prompt.
//
// The stored copy is a display convenience beside jobs.description, never a replacement for
// it — a posting whose restructuring failed or was rejected simply renders its original body.
package descstructure

import (
	"errors"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Version stamps jobs.description_structured_version. Bump it when the prompt, the shape or
// the validation changes in a way that should re-process the catalogue: the worker picks every
// row whose stamp is below it. 0 is reserved for "never structured".
const Version = 3

// Section kinds. The set is closed so the page can order and label sections deterministically
// and so an unrecognised model label cannot reach the wire shape; anything outside it is
// folded to KindOther by Sanitize.
const (
	KindKeyFacts         = "key_facts"
	KindSummary          = "summary"
	KindResponsibilities = "responsibilities"
	KindRequirements     = "requirements"
	KindNiceToHave       = "nice_to_have"
	KindBenefits         = "benefits"
	KindHowToApply       = "how_to_apply"
	KindAboutCompany     = "about_company"
	KindOther            = "other"
)

var kinds = []string{
	KindKeyFacts, KindSummary, KindResponsibilities, KindRequirements, KindNiceToHave,
	KindBenefits, KindHowToApply, KindAboutCompany, KindOther,
}

// Bounds on what one structured description may hold. They are generous for any real posting
// and exist so a runaway generation cannot become a stored payload.
const (
	maxSections       = 12
	maxItemsPerSect   = 60
	maxHeadingRunes   = 120
	maxItemRunes      = 1500
	minGroundedShare  = 0.8  // share of an item's words that must occur in the source
	maxGrowth         = 1.25 // output may not exceed the source's length by more than this factor
	minCoverage       = 0.35 // output may not keep less than this share of a non-trivial source
	coverageFloorSize = 600  // sources shorter than this (runes) skip the coverage floor
)

// Structured is the stored and served shape. Every field is optional on the wire; Validate
// decides what is publishable.
type Structured struct {
	Sections []Section `json:"sections"`
}

// Section is one headed block: free paragraphs and/or bullets, in the order the posting
// states them. Heading is in the posting's own language.
type Section struct {
	Kind       string   `json:"kind"`
	Heading    string   `json:"heading"`
	Paragraphs []string `json:"paragraphs"`
	Bullets    []string `json:"bullets"`
}

// Sentinel causes the runner classifies on. They mean the POSTING (or the model's reading of
// it) is the problem, not the gateway, so they are bounded by attempts rather than refunded.
var (
	errUnparseableResponse = errors.New("descstructure: unparseable model response")
	errInvalid             = errors.New("descstructure: invalid structured description")
)

// PostingAtFault reports whether err is a failure of this posting's own text or the model's
// reading of it — as opposed to a transport or gateway fault, which says nothing about the
// posting and must not consume its attempts.
func PostingAtFault(err error) bool {
	return errors.Is(err, errUnparseableResponse) || errors.Is(err, errInvalid) || errors.Is(err, errTooLong)
}

var (
	reTag      = regexp.MustCompile(`(?s)<[^>]*>`)
	reBreak    = regexp.MustCompile(`(?i)<\s*(br|/p|/div|/h[1-6]|/tr|/ul|/ol)\b[^>]*>`)
	reLI       = regexp.MustCompile(`(?i)<\s*li\b[^>]*>`)
	reScript   = regexp.MustCompile(`(?is)<\s*(script|style)\b.*?</\s*(script|style)\s*>`)
	reSpaces   = regexp.MustCompile(`[ \t\x{00a0}]+`)
	reBlank    = regexp.MustCompile(`\n{3,}`)
	reURL      = regexp.MustCompile(`https?://[^\s<>"')\]]+`)
	reEmail    = regexp.MustCompile(`[\p{L}\p{N}._%+-]+@[\p{L}\p{N}.-]+\.[\p{L}]{2,}`)
	reBulletLd = regexp.MustCompile(`^[\s\-*•·●▪◦‣–—]+`)
)

// PlainText flattens a scraped description (HTML or text) into the line-structured plain text
// the model reads and the grounding check compares against: block ends become newlines, list
// items become "- " lines, tags and entities disappear. It is the same text on both sides, so a
// fact the model copied verbatim can never look ungrounded because of markup.
func PlainText(src string) string {
	s := reScript.ReplaceAllString(src, " ")
	s = reLI.ReplaceAllString(s, "\n- ")
	s = reBreak.ReplaceAllString(s, "\n")
	s = reTag.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, "\r", "")
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(reSpaces.ReplaceAllString(l, " "))
	}
	s = strings.Join(lines, "\n")
	s = reBlank.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}

// Sanitize cleans the model's output in place: unknown kinds fold to "other", whitespace and
// stray bullet glyphs go, empty items and empty sections are dropped. It never invents
// anything, so it cannot make a payload more valid than the model made it — that is Validate's
// job — only remove the formatting noise that would otherwise fail it.
func (s *Structured) Sanitize() {
	out := s.Sections[:0]
	for _, sec := range s.Sections {
		sec.Kind = strings.TrimSpace(strings.ToLower(sec.Kind))
		if !validKind(sec.Kind) {
			sec.Kind = KindOther
		}
		sec.Heading = cleanLine(sec.Heading)
		sec.Paragraphs = cleanItems(sec.Paragraphs, false)
		sec.Bullets = cleanItems(sec.Bullets, true)
		if len(sec.Paragraphs) == 0 && len(sec.Bullets) == 0 {
			continue
		}
		out = append(out, sec)
	}
	s.Sections = out
}

func validKind(k string) bool {
	for _, v := range kinds {
		if v == k {
			return true
		}
	}
	return false
}

func cleanLine(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(reSpaces.ReplaceAllString(strings.ReplaceAll(s, "\n", " "), " "))
}

func cleanItems(items []string, bullets bool) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		it = cleanLine(it)
		if bullets {
			it = strings.TrimSpace(reBulletLd.ReplaceAllString(it, ""))
		}
		if it == "" {
			continue
		}
		if len(out) > 0 && out[len(out)-1] == it {
			continue
		}
		out = append(out, it)
	}
	return out
}

// Validate is the guard that stands between a model's output and the page. It does not ask
// whether the structure is nice; it asks whether the model stayed a typesetter:
//
//   - the shape is within bounds and every section says something;
//   - every item's words come from the source (minGroundedShare), so a paraphrase may drop a
//     connective but cannot introduce a duty, a benefit or a requirement the posting lacks;
//   - every number, URL and email address in the output appears in the source — the facts an
//     invented sentence is most likely to carry and a reader is most likely to act on;
//   - it neither pads (maxGrowth) nor silently drops most of the posting (minCoverage).
//
// source is the same PlainText the model was given.
func (s Structured) Validate(source string) error {
	if len(s.Sections) == 0 {
		return errors.New("no sections")
	}
	if len(s.Sections) > maxSections {
		return fmt.Errorf("%d sections (max %d)", len(s.Sections), maxSections)
	}
	srcWords := wordSet(source)
	srcLower := strings.ToLower(source)
	outRunes := 0
	for i, sec := range s.Sections {
		if !validKind(sec.Kind) {
			return fmt.Errorf("section %d: unknown kind %q", i, sec.Kind)
		}
		if sec.Heading == "" || utf8.RuneCountInString(sec.Heading) > maxHeadingRunes {
			return fmt.Errorf("section %d: heading empty or over %d runes", i, maxHeadingRunes)
		}
		if n := len(sec.Paragraphs) + len(sec.Bullets); n == 0 || n > maxItemsPerSect {
			return fmt.Errorf("section %d: %d items (want 1..%d)", i, n, maxItemsPerSect)
		}
		for _, item := range append(append([]string{}, sec.Paragraphs...), sec.Bullets...) {
			if utf8.RuneCountInString(item) > maxItemRunes {
				return fmt.Errorf("section %d: item over %d runes", i, maxItemRunes)
			}
			if err := grounded(groundedPart(sec.Kind, item), srcWords, srcLower); err != nil {
				return fmt.Errorf("section %d: %w", i, err)
			}
			outRunes += utf8.RuneCountInString(item)
		}
	}
	srcRunes := utf8.RuneCountInString(source)
	if float64(outRunes) > maxGrowth*float64(srcRunes)+200 {
		return fmt.Errorf("output %d runes exceeds %.2fx the %d-rune source", outRunes, maxGrowth, srcRunes)
	}
	if srcRunes >= coverageFloorSize && float64(outRunes) < minCoverage*float64(srcRunes) {
		return fmt.Errorf("output %d runes keeps under %.0f%% of the %d-rune source", outRunes, minCoverage*100, srcRunes)
	}
	return nil
}

// groundedPart is the part of an item that must come from the source. A key_facts bullet reads
// "Label: value": the label is the typesetter's own plain-language caption ("Salary", "Job
// type") and is rarely a word the posting uses, so only the value is held to the source.
func groundedPart(kind, item string) string {
	if kind != KindKeyFacts {
		return item
	}
	if i := strings.IndexAny(item, ":："); i >= 0 {
		return item[i+1:]
	}
	return item
}

// grounded checks one item against the source.
func grounded(item string, srcWords map[string]struct{}, srcLower string) error {
	for _, u := range reURL.FindAllString(item, -1) {
		u = strings.ToLower(strings.TrimRight(u, ".,;:"))
		if !strings.Contains(srcLower, u) && !strings.Contains(unescapeURLText(srcLower), unescapeURLText(u)) {
			return fmt.Errorf("url %q not in source", u)
		}
	}
	for _, e := range reEmail.FindAllString(item, -1) {
		if !strings.Contains(srcLower, strings.ToLower(e)) {
			return fmt.Errorf("email %q not in source", e)
		}
	}
	words := words(item)
	if len(words) == 0 {
		return nil
	}
	found := 0
	for _, w := range words {
		if _, ok := srcWords[w]; ok {
			found++
			continue
		}
		// A number the source does not contain is never a rewording.
		if hasDigit(w) {
			return fmt.Errorf("number %q not in source", w)
		}
	}
	if share := float64(found) / float64(len(words)); share < minGroundedShare {
		return fmt.Errorf("only %.0f%% of an item's words occur in the source: %q", share*100, truncate(item, 80))
	}
	return nil
}

// unescapeURLText decodes %XX escapes so a link the model wrote readably still matches the
// same link stored percent-encoded in the source, and the reverse. Text that is not valid
// escaping is returned unchanged.
func unescapeURLText(s string) string {
	if d, err := url.PathUnescape(s); err == nil {
		return d
	}
	return s
}

// asciiDigit folds Bengali digits to ASCII so "২২" in the source and "22" in the output are
// the same number. Every other rune is returned unchanged.
func asciiDigit(r rune) rune {
	if r >= '০' && r <= '৯' {
		return '0' + (r - '০')
	}
	return r
}

func hasDigit(w string) bool {
	for _, r := range w {
		if unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

// words splits text into lowercase letter/digit runs. Marks stay attached (Bangla vowel signs
// are combining marks), and a one-rune token is dropped as too weak to prove anything.
func words(s string) []string {
	f := strings.FieldsFunc(strings.Map(asciiDigit, strings.ToLower(s)), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
	})
	out := f[:0]
	for _, w := range f {
		if utf8.RuneCountInString(w) >= 2 || hasDigit(w) {
			out = append(out, w)
		}
	}
	return out
}

func wordSet(s string) map[string]struct{} {
	set := map[string]struct{}{}
	for _, w := range words(s) {
		set[w] = struct{}{}
	}
	return set
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
