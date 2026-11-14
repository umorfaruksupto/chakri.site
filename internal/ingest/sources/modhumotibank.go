package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/strelov1/freehire/internal/dict/classify"
)

// The bank's career page calls this public endpoint to render its job cards.
// It carries the descriptions too, so no browser or authenticated form is needed.
func (st *ccpSite) modhumotiBank(ctx context.Context, e CompanyEntry) ([]Job, error) {
	body, err := st.text(ctx, "https://career.modhumotibank.net/JobCircular/GetAllJobCircular/")
	if err != nil {
		return nil, err
	}
	var groups []struct {
		Jobs []struct {
			ID               int    `json:"JobPostedId"`
			Token            string `json:"JobPostedIdEncypt"`
			Title            string `json:"PurposeOfJob"`
			Responsibilities string `json:"JobResponsibilities_a"`
			Qualifications   string `json:"RequiredQualification"`
			Experience       string `json:"AreaOfExperience"`
			Certification    string `json:"RequiredCertification"`
			Location         string `json:"JobLocation"`
			Area             string `json:"ServiceArea"`
			Published        string `json:"JobPublishDate"`
			Deadline         string `json:"JobExpireDate"`
			Years            int    `json:"ExperienceMinimum"`
		} `json:"JobDetailsList"`
	}
	if err := json.Unmarshal([]byte(body), &groups); err != nil {
		return nil, fmt.Errorf("Modhumoti Bank listing: %w", err)
	}
	if groups == nil {
		return nil, fmt.Errorf("Modhumoti Bank listing missing")
	}
	var jobs []Job
	for _, group := range groups {
		for _, p := range group.Jobs {
			deadline := modhumotiDate(p.Deadline)
			if p.ID == 0 || p.Token == "" || p.Title == "" || deadline == nil || bdLowSkillTitle(p.Title, "") {
				continue
			}
			end := time.Date(deadline.Year(), deadline.Month(), deadline.Day(), 23, 59, 59, 0, bdTZ)
			if end.Before(time.Now()) {
				continue
			}
			link := "https://career.modhumotibank.net/JobCircular/JobDetails?" + url.Values{"jobId": {p.Token}}.Encode()
			loc := p.Location
			if loc == "" {
				loc = p.Area
			}
			category := classify.Parse(p.Title).Category
			if category == "" {
				category = "finance"
			}
			jobs = append(jobs, Job{
				ExternalID: ccpID(link), URL: link, Title: ccpClean(p.Title), Company: e.Company,
				Location: loc, FallbackCountries: []string{"bd"}, Category: category,
				Description: sanitizeHTML(p.Responsibilities + p.Qualifications + p.Experience + p.Certification),
				PostedAt:    NotFuture(modhumotiDate(p.Published)), ApplicationDeadline: &end,
				ExperienceYearsMin: &p.Years,
			})
		}
	}
	return jobs, nil
}

func modhumotiDate(raw string) *time.Time {
	if !strings.HasPrefix(raw, "/Date(") || !strings.HasSuffix(raw, ")/") {
		return nil
	}
	ms, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimPrefix(raw, "/Date("), ")/"), 10, 64)
	if err != nil || ms <= 0 {
		return nil
	}
	t := time.UnixMilli(ms).In(bdTZ)
	return &t
}
