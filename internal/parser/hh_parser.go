package parser

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"job-intel/internal/domain"
)

const (
	hhBaseURL       = "https://api.hh.ru"
	hhVacanciesURL  = "https://api.hh.ru/vacancies"
	hhUserAgent     = "job-intel/1.0 (github.com/user/job-intel)"
	hhPerPage       = 20
	hhMaxConcurrent = 8
)

// HHFilters holds optional search filters for the hh.ru API.
// Zero values are ignored — only non-zero fields are sent as query parameters.
type HHFilters struct {
	// Experience level: noExperience | between1And3 | between3And6 | moreThan6
	Experience string
	// Work format: REMOTE | ONSITE | HYBRID
	WorkFormat string
	// Minimum salary (0 = not set).
	Salary int
	// Currency code used when Salary > 0: RUR | USD | EUR.
	CurrencyCode string
	// Return only vacancies with a stated salary.
	OnlyWithSalary bool
	// Search period in days: 0 = all time, or 1 | 3 | 7 | 14 | 30.
	SearchPeriod int
	// Sort order: relevance | publication_time | salary_desc | salary_asc.
	OrderBy string
}

// HHParser fetches and parses job vacancies from hh.ru via the public REST API.
// pages controls how many listing pages are fetched (each page = 20 vacancies).
type HHParser struct {
	client  *http.Client
	query   string
	pages   int
	filters HHFilters
}

// NewHHParser returns an HHParser.
// Pass a custom client to override the default 15-second timeout.
// pages is the number of listing pages to fetch (clamped to ≥1).
// filters holds optional search parameters sent to the hh.ru API.
func NewHHParser(client *http.Client, query string, pages int, filters HHFilters) *HHParser {
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	if pages < 1 {
		pages = 1
	}
	return &HHParser{client: client, query: query, pages: pages, filters: filters}
}

// ── JSON response types ───────────────────────────────────────────────────────

type hhListResponse struct {
	Items []hhVacancy `json:"items"`
}

type hhVacancy struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	AlternateURL string `json:"alternate_url"`
	Employer     struct {
		Name string `json:"name"`
	} `json:"employer"`
	Salary     *hhSalary `json:"salary"`
	Experience *struct {
		ID string `json:"id"`
	} `json:"experience"`
	PublishedAt string `json:"published_at"`
}

type hhSalary struct {
	From     *int   `json:"from"`
	To       *int   `json:"to"`
	Currency string `json:"currency"`
}

type hhDetail struct {
	Description string `json:"description"`
	KeySkills   []struct {
		Name string `json:"name"`
	} `json:"key_skills"`
}

// ── Parse ─────────────────────────────────────────────────────────────────────

// Parse fetches vacancy listings from hh.ru (up to p.pages pages) and enriches
// each vacancy with a full description and key_skills from the detail endpoint.
// Detail page requests are concurrent, capped at hhMaxConcurrent goroutines.
func (p *HHParser) Parse() ([]domain.Job, error) {
	var vacancies []hhVacancy

	for page := 0; page < p.pages; page++ {
		batch, err := p.fetchList(page)
		if err != nil {
			return nil, err
		}
		vacancies = append(vacancies, batch...)
		if len(batch) < hhPerPage {
			// Last page returned fewer results than requested — no more pages.
			break
		}
	}

	jobs := make([]domain.Job, len(vacancies))
	for i, v := range vacancies {
		jobs[i] = toJob(v)
	}

	// Enrich each job with description and key_skills from the detail endpoint.
	// A failed detail fetch is non-fatal: the job is kept with empty fields.
	var wg sync.WaitGroup
	sem := make(chan struct{}, hhMaxConcurrent)

	for i := range jobs {
		if vacancies[i].ID == "" {
			continue
		}
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			detail, err := p.fetchDetail(vacancies[i].ID)
			if err != nil {
				return
			}
			jobs[i].Description = stripHTML(detail.Description)
			if len(detail.KeySkills) > 0 {
				skills := make([]string, len(detail.KeySkills))
				for j, ks := range detail.KeySkills {
					skills[j] = ks.Name
				}
				jobs[i].Skills = skills
			}
		}(i)
	}
	wg.Wait()

	return jobs, nil
}

// ── Helpers ───────────────────────────────────────────────────────────────────

func (p *HHParser) fetchList(page int) ([]hhVacancy, error) {
	u, _ := url.Parse(hhVacanciesURL)
	q := u.Query()
	if p.query != "" {
		q.Set("text", p.query)
	}
	q.Set("per_page", fmt.Sprintf("%d", hhPerPage))
	q.Set("page", fmt.Sprintf("%d", page))

	f := p.filters
	if f.Experience != "" {
		q.Set("experience", f.Experience)
	}
	if f.WorkFormat != "" {
		q.Set("work_format", f.WorkFormat)
	}
	if f.Salary > 0 {
		q.Set("salary", strconv.Itoa(f.Salary))
		if f.CurrencyCode != "" {
			q.Set("currency_code", f.CurrencyCode)
		}
	}
	if f.OnlyWithSalary {
		q.Set("only_with_salary", "true")
	}
	if f.SearchPeriod > 0 {
		q.Set("search_period", strconv.Itoa(f.SearchPeriod))
	}
	if f.OrderBy != "" {
		q.Set("order_by", f.OrderBy)
	}

	u.RawQuery = q.Encode()

	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("hh: build list request: %w", err)
	}
	req.Header.Set("User-Agent", hhUserAgent)

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("hh: fetch list page %d: %w", page, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("hh: list page %d: unexpected status %d", page, resp.StatusCode)
	}

	var result hhListResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("hh: decode list page %d: %w", page, err)
	}
	return result.Items, nil
}

func (p *HHParser) fetchDetail(id string) (*hhDetail, error) {
	detailURL := fmt.Sprintf("%s/vacancies/%s", hhBaseURL, id)
	req, err := http.NewRequest(http.MethodGet, detailURL, nil)
	if err != nil {
		return nil, fmt.Errorf("hh: build detail request %s: %w", id, err)
	}
	req.Header.Set("User-Agent", hhUserAgent)

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("hh: fetch detail %s: %w", id, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("hh: detail %s: unexpected status %d", id, resp.StatusCode)
	}

	var d hhDetail
	if err := json.NewDecoder(resp.Body).Decode(&d); err != nil {
		return nil, fmt.Errorf("hh: decode detail %s: %w", id, err)
	}
	return &d, nil
}

// toJob maps an hhVacancy to a domain.Job, populating all fields available
// from the list endpoint. Description and Skills are filled later by the caller.
func toJob(v hhVacancy) domain.Job {
	job := domain.Job{
		SourceID:    v.ID,
		Title:       v.Name,
		Company:     v.Employer.Name,
		URL:         v.AlternateURL,
		Source:      domain.SourceHH,
		Fingerprint: fingerprint(v.Name, v.Employer.Name, v.AlternateURL),
		CollectedAt: time.Now(),
	}

	if v.Salary != nil {
		s := &domain.Salary{Currency: v.Salary.Currency}
		if v.Salary.From != nil {
			s.Min = *v.Salary.From
		}
		if v.Salary.To != nil {
			s.Max = *v.Salary.To
		}
		job.Salary = s
	}

	if v.Experience != nil {
		job.Level = mapLevel(v.Experience.ID)
	}

	if v.PublishedAt != "" {
		// HH API returns timestamps without colon in timezone offset (e.g. +0300),
		// which does not match time.RFC3339 ("Z07:00"). Try both layouts.
		for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05-0700"} {
			if t, err := time.Parse(layout, v.PublishedAt); err == nil {
				job.PostedAt = &t
				break
			}
		}
	}

	return job
}

// mapLevel converts an hh.ru experience ID to a domain.Level.
func mapLevel(experienceID string) domain.Level {
	switch experienceID {
	case "noExperience":
		return domain.LevelJunior
	case "between1And3":
		return domain.LevelMiddle
	case "between3And6", "moreThan6":
		return domain.LevelSenior
	default:
		return ""
	}
}

var htmlTagRe = regexp.MustCompile(`<[^>]+>`)

// stripHTML removes HTML tags and unescapes HTML entities, returning plain text
// with collapsed whitespace — suitable for skill keyword extraction.
func stripHTML(s string) string {
	s = htmlTagRe.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	return strings.Join(strings.Fields(s), " ")
}
