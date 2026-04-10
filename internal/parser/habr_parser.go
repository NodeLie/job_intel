package parser

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"

	"job-intel/internal/domain"
)

const (
	habrBaseURL      = "https://career.habr.com"
	habrVacanciesURL = "https://career.habr.com/vacancies"

	// maxConcurrentDetailFetches caps the number of parallel HTTP requests
	// to individual job pages so we don't overwhelm Habr Career.
	maxConcurrentDetailFetches = 8
)

// HabrParser fetches and parses job vacancies from Habr Career.
// It targets a single page; no pagination or retries are performed.
type HabrParser struct {
	client *http.Client
	query  string // optional search keyword, e.g. "Go-разработчик"
}

// NewHabrParser returns a HabrParser with a default HTTP client.
// Pass a custom client (e.g. with a longer timeout) when needed.
// query filters the vacancies listing by keyword (empty means no filter).
func NewHabrParser(client *http.Client, query string) *HabrParser {
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	return &HabrParser{client: client, query: query}
}

// listURL builds the vacancies listing URL, appending the search keyword
// as the "q" query parameter when one is set.
func (p *HabrParser) listURL() string {
	if p.query == "" {
		return habrVacanciesURL
	}
	u, _ := url.Parse(habrVacanciesURL)
	q := u.Query()
	q.Set("q", p.query)
	u.RawQuery = q.Encode()
	return u.String()
}

// Parse fetches the Habr Career vacancies listing page, extracts each vacancy
// card, then fetches every individual job page to populate Description.
// Requests are sequential; no concurrency or retries are applied.
func (p *HabrParser) Parse() ([]domain.Job, error) {
	listURL := p.listURL()
	resp, err := p.client.Get(listURL)
	if err != nil {
		return nil, fmt.Errorf("habr: fetch %s: %w", listURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("habr: unexpected status %d", resp.StatusCode)
	}

	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("habr: parse HTML: %w", err)
	}

	jobs := extractJobs(doc)

	// Enrich each job with its full description fetched from the detail page.
	// Requests run concurrently; a semaphore caps the number of parallel
	// connections so we don't overwhelm Habr Career. A failed fetch is
	// non-fatal: the job is kept with an empty description.
	var wg sync.WaitGroup
	sem := make(chan struct{}, maxConcurrentDetailFetches)

	for i := range jobs {
		if jobs[i].URL == "" {
			continue
		}
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			desc, err := p.fetchDescription(jobs[i].URL)
			if err == nil {
				jobs[i].Description = desc
			}
		}(i)
	}
	wg.Wait()

	return jobs, nil
}

// fetchDescription fetches a single job detail page and extracts the
// description text.
//
// Habr Career job detail page structure (as of 2026):
//
//	<div class="vacancy-description__text">
//	  <p>We are looking for...</p>
//	  <ul><li>Requirement 1</li></ul>
//	</div>
//
// The outer div wraps all prose, bullet lists, and headings that make up the
// posting body. Taking its full text content (with whitespace normalised)
// gives a clean plain-text description suitable for keyword extraction.
func (p *HabrParser) fetchDescription(jobURL string) (string, error) {
	resp, err := p.client.Get(jobURL)
	if err != nil {
		return "", fmt.Errorf("habr: fetch detail %s: %w", jobURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("habr: detail page status %d for %s", resp.StatusCode, jobURL)
	}

	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return "", fmt.Errorf("habr: parse detail HTML: %w", err)
	}

	return extractDescription(doc), nil
}

// extractDescription pulls plain text from the job description block.
// Inner whitespace is collapsed so the result is suitable for keyword search
// without further normalisation by the caller.
func extractDescription(doc *goquery.Document) string {
	// .vacancy-description__text contains the full posting body.
	raw := doc.Find(".vacancy-description__text").Text()
	// Collapse runs of whitespace (newlines, tabs, multiple spaces) into a
	// single space so the extractor does not have to handle them.
	return strings.Join(strings.Fields(raw), " ")
}

// extractJobs walks the parsed document and maps each vacancy card to a domain.Job.
//
// Habr Career HTML structure (as of 2026):
//
//	<div class="vacancy-card">
//	  <div class="vacancy-card__info">
//	    <div class="vacancy-card__title">
//	      <a href="/vacancies/123456">Senior Go Developer</a>
//	    </div>
//	    <div class="vacancy-card__company">
//	      <a class="vacancy-card__company-title" href="/companies/acme">Acme Corp</a>
//	    </div>
//	  </div>
//	</div>
func extractJobs(doc *goquery.Document) []domain.Job {
	now := time.Now()
	var jobs []domain.Job

	// Each top-level vacancy is wrapped in .vacancy-card.
	doc.Find(".vacancy-card").Each(func(_ int, card *goquery.Selection) {
		// .vacancy-card__title a holds the position name and the relative URL.
		titleEl := card.Find(".vacancy-card__title a")
		title := strings.TrimSpace(titleEl.Text())

		// href is a relative path like /vacancies/123456; prepend the base URL.
		href, _ := titleEl.Attr("href")
		jobURL := ""
		if href != "" {
			jobURL = habrBaseURL + href
		}

		// .vacancy-card__company-title is the anchor inside the company block.
		company := strings.TrimSpace(card.Find(".vacancy-card__company-title").Text())

		// Skip cards that yielded no meaningful data.
		if title == "" && jobURL == "" {
			return
		}

		jobs = append(jobs, domain.Job{
			Title:       title,
			Company:     company,
			URL:         jobURL,
			Source:      domain.SourceHabr,
			Fingerprint: fingerprint(title, company, jobURL),
			CollectedAt: now,
		})
	})

	return jobs
}

