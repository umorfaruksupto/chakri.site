package enrich

import "github.com/strelov1/freehire/internal/platform/llm"

// CircularSummary is a plain-text reading aid. The original posting remains the
// authority for eligibility, application instructions and deadlines.
type CircularSummary struct {
	Role         string   `json:"role"`
	Requirements []string `json:"requirements"`
	Deadline     string   `json:"deadline"`
	Salary       string   `json:"salary"`
	HowToApply   string   `json:"how_to_apply"`
}

func sanitizeCircularSummary(s *CircularSummary) *CircularSummary {
	if s == nil {
		return nil
	}
	s.Role = llm.TrimTruncateRunes(s.Role, 600)
	s.Deadline = llm.TrimTruncateRunes(s.Deadline, 200)
	s.Salary = llm.TrimTruncateRunes(s.Salary, 400)
	s.HowToApply = llm.TrimTruncateRunes(s.HowToApply, 1200)
	if len(s.Requirements) > 12 {
		s.Requirements = s.Requirements[:12]
	}
	for i := range s.Requirements {
		s.Requirements[i] = llm.TrimTruncateRunes(s.Requirements[i], 600)
	}
	return s
}
