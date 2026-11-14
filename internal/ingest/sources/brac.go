package sources

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// brac adapts the public job API behind careers.brac.net, the only channel BRAC, Bangladesh's
// largest NGO, recruits through. One employer and one endpoint, so it is boardless. The list
// answer already carries each post's full text, so a crawl costs a request per hundred posts.
type brac struct {
	http JSONGetter
}

const (
	bracAPI      = "https://er-api.brac.net/api/v1/job/public/job-posts/"
	bracJobsPage = "https://careers.brac.net/jobs/"
	bracPageSize = 100
	bracMaxPages = 20
)

// NewBRAC builds the BRAC adapter over the given HTTP client.
func NewBRAC(c JSONGetter) Source { return brac{http: c} }

func (brac) Provider() string { return "brac" }

func (brac) boardless() {}

type bracPost struct {
	ID               int    `json:"id"`
	Title            string `json:"job_title"`
	Slug             string `json:"slug"`
	EmployeeType     string `json:"employee_type"`
	Purpose          string `json:"job_purpose"`
	Description      string `json:"job_description"`
	Responsibilities string `json:"key_responsibilities"`
	Knowledge        string `json:"required_knowledge"`
	Skills           string `json:"required_skills"`
	Competencies     string `json:"required_competencies"`
	Additional       string `json:"additional_job_requirements"`
	Education        string `json:"education_details"`
	Experience       string `json:"experience_details"`
	Location         string `json:"job_location_details"`
	Deadline         string `json:"application_deadline"`
	Published        string `json:"published_date"`
	Status           string `json:"status"`
	External         bool   `json:"is_external_job"`
	Intern           bool   `json:"is_intern"`
}

func (b brac) Fetch(ctx context.Context, _ CompanyEntry) ([]Job, error) {
	now := time.Now()
	var jobs []Job
	for page := 0; page < bracMaxPages; page++ {
		var res struct {
			Count   int        `json:"count"`
			Next    *string    `json:"next"`
			Results []bracPost `json:"results"`
		}
		u := fmt.Sprintf("%s?limit=%d&offset=%d", bracAPI, bracPageSize, page*bracPageSize)
		if err := b.http.GetJSON(ctx, u, &res); err != nil {
			// A truncated walk would read as closed postings, so any failed page fails the run.
			return nil, fmt.Errorf("brac: offset %d: %w", page*bracPageSize, err)
		}
		for _, p := range res.Results {
			if job, ok := p.toJob(now); ok {
				jobs = append(jobs, job)
			}
		}
		if res.Next == nil || len(res.Results) == 0 {
			return jobs, nil
		}
	}
	return nil, fmt.Errorf("brac: more than %d pages", bracMaxPages)
}

// toJob maps a post, ok=false for one not open to outsiders, not live or past its last date.
func (p bracPost) toJob(now time.Time) (Job, bool) {
	title := ccpClean(p.Title)
	if title == "" || p.ID == 0 || !p.External || !strings.EqualFold(p.Status, "Live") || bdLowSkillTitle(title, "") {
		return Job{}, false
	}
	job := Job{
		ExternalID:         strconv.Itoa(p.ID),
		URL:                bracJobsPage + p.Slug,
		Title:              title,
		Company:            "BRAC",
		Location:           ccpClean(p.Location),
		Description:        p.body(),
		FallbackCountries:  []string{"bd"},
		EmploymentType:     p.employment(),
		ExperienceYearsMin: bracYears(p.Experience),
		Category:           bdCategory(title, ""),
	}
	if t, ok := bracTime(p.Published); ok {
		job.PostedAt = NotFuture(&t)
	}
	if t, ok := bracTime(p.Deadline); ok {
		// The last date is a calendar day: the application stays open until it ends.
		end := time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 0, 0, bdTZ)
		if end.Before(now) {
			return Job{}, false
		}
		job.ApplicationDeadline = &end
	}
	return job, true
}

func (p bracPost) body() string {
	var b strings.Builder
	for _, s := range []struct{ head, text string }{
		{"Job purpose", p.Purpose},
		{"About the role", p.Description},
		{"Key responsibilities", p.Responsibilities},
		{"Required knowledge", p.Knowledge},
		{"Required skills", p.Skills},
		{"Required competencies", p.Competencies},
		{"Additional requirements", p.Additional},
		{"Education", p.Education},
		{"Experience", p.Experience},
	} {
		if strings.TrimSpace(s.text) != "" {
			fmt.Fprintf(&b, "<h3>%s</h3>%s", s.head, s.text)
		}
	}
	return sanitizeHTML(b.String())
}

// employment maps the two structured values that name a term; "SERVICE" and the Aarong staff
// types name none, and the dictionary reads the text for those.
func (p bracPost) employment() string {
	switch {
	case p.Intern:
		return "internship"
	case strings.EqualFold(p.EmployeeType, "REGULAR"):
		return "full_time"
	case strings.EqualFold(p.EmployeeType, "CONTRACT"):
		return "contract"
	}
	return ""
}

var bracBareYears = regexp.MustCompile(`^\d{1,2}$`)

// bracYears reads the field only when it is a bare number; it is free text on some posts.
func bracYears(s string) *int {
	s = strings.TrimSpace(s)
	if !bracBareYears.MatchString(s) {
		return nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return nil
	}
	return &n
}

func bracTime(s string) (time.Time, bool) {
	t, err := time.ParseInLocation("2006-01-02 15:04:05", strings.TrimSpace(s), bdTZ)
	return t, err == nil
}
