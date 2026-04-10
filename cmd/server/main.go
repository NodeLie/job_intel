// cmd/server/main.go — HTTP server that exposes job-intel data as a REST API
// and serves the web UI from the ./web directory.
//
// Endpoints:
//
//	GET /jobs              — returns all stored jobs as JSON
//	GET /stats?top=N       — returns top N skills by frequency (default 20)
//	POST /fetch            — triggers FetchAndStoreJobs; body: {"keyword":"Go"}
//	GET /fetch/status      — returns current fetch state
//	GET /                  — serves web/index.html
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"job-intel/internal/analyzer"
	"job-intel/internal/domain"
	"job-intel/internal/parser"
	"job-intel/internal/repository"
	"job-intel/internal/service"
)

// salaryResponse is the salary sub-object in jobResponse.
type salaryResponse struct {
	Min      int    `json:"min,omitempty"`
	Max      int    `json:"max,omitempty"`
	Currency string `json:"currency,omitempty"`
}

// jobResponse is the JSON shape returned by GET /jobs.
type jobResponse struct {
	ID          string          `json:"id"`
	Title       string          `json:"title"`
	Company     string          `json:"company"`
	URL         string          `json:"url"`
	Skills      []string        `json:"skills"`
	Level       string          `json:"level,omitempty"`
	Source      string          `json:"source,omitempty"`
	Salary      *salaryResponse `json:"salary,omitempty"`
	PostedAt    *time.Time      `json:"posted_at,omitempty"`
	CollectedAt time.Time       `json:"collected_at"`
}

// skillStat is one entry in the GET /stats response.
type skillStat struct {
	Skill string `json:"skill"`
	Count int    `json:"count"`
}

// statusResponse is returned by POST /fetch and GET /fetch/status.
type statusResponse struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

// fetchRequest is the body expected by POST /fetch.
type fetchRequest struct {
	Keyword        string `json:"keyword"`
	Source         string `json:"source"`           // "habr" | "hh"; defaults to "habr"
	Pages          int    `json:"pages"`            // hh only; number of listing pages (default 1)
	Experience     string `json:"experience"`       // hh: noExperience|between1And3|between3And6|moreThan6
	WorkFormat     string `json:"work_format"`      // hh: REMOTE|ONSITE|HYBRID
	Salary         int    `json:"salary"`           // hh: minimum salary (0 = any)
	CurrencyCode   string `json:"currency_code"`    // hh: RUR|USD|EUR
	OnlyWithSalary bool   `json:"only_with_salary"` // hh: only vacancies with stated salary
	SearchPeriod   int    `json:"search_period"`    // hh: days — 0=all|1|3|7|14|30
	OrderBy        string `json:"order_by"`         // hh: relevance|publication_time|salary_desc|salary_asc
}

func toJobResponse(j domain.Job) jobResponse {
	skills := j.Skills
	if skills == nil {
		skills = []string{}
	}
	r := jobResponse{
		ID:          j.ID,
		Title:       j.Title,
		Company:     j.Company,
		URL:         j.URL,
		Skills:      skills,
		Level:       string(j.Level),
		Source:      string(j.Source),
		CollectedAt: j.CollectedAt,
	}
	if j.Salary != nil {
		r.Salary = &salaryResponse{
			Min:      j.Salary.Min,
			Max:      j.Salary.Max,
			Currency: j.Salary.Currency,
		}
	}
	r.PostedAt = j.PostedAt
	return r
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}

	repo := repository.NewMemoryJobRepository()
	ext := analyzer.NewSkillExtractor()

	// fetchMu serialises concurrent /fetch requests.
	var (
		fetchMu  sync.Mutex
		fetching bool
	)

	mux := http.NewServeMux()

	// ── GET /jobs ─────────────────────────────────────────────────
	mux.HandleFunc("GET /jobs", func(w http.ResponseWriter, r *http.Request) {
		jobs, err := repo.List()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, statusResponse{"error", err.Error()})
			return
		}
		out := make([]jobResponse, len(jobs))
		for i, j := range jobs {
			out[i] = toJobResponse(j)
		}
		writeJSON(w, http.StatusOK, out)
	})

	// ── GET /stats?top=N ──────────────────────────────────────────
	mux.HandleFunc("GET /stats", func(w http.ResponseWriter, r *http.Request) {
		topN := 20
		if s := r.URL.Query().Get("top"); s != "" {
			if n, err := strconv.Atoi(s); err == nil && n > 0 {
				topN = n
			}
		}

		jobs, err := repo.List()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, statusResponse{"error", err.Error()})
			return
		}

		counts := analyzer.CountSkills(jobs)
		top := analyzer.TopSkills(counts, topN)

		stats := make([]skillStat, len(top))
		for i, skill := range top {
			stats[i] = skillStat{Skill: skill, Count: counts[skill]}
		}
		writeJSON(w, http.StatusOK, stats)
	})

	// ── POST /fetch ───────────────────────────────────────────────
	mux.HandleFunc("POST /fetch", func(w http.ResponseWriter, r *http.Request) {
		var req fetchRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, statusResponse{"error", "invalid JSON body"})
			return
		}
		keyword := strings.TrimSpace(req.Keyword)
		if keyword == "" {
			writeJSON(w, http.StatusBadRequest, statusResponse{"error", "keyword must not be empty"})
			return
		}

		fetchMu.Lock()
		if fetching {
			fetchMu.Unlock()
			writeJSON(w, http.StatusConflict, statusResponse{"busy", "fetch already in progress"})
			return
		}
		fetching = true
		fetchMu.Unlock()

		// Build a fresh parser for this keyword and wrap it in a service.
		pages := req.Pages
		if pages < 1 {
			pages = 1
		}
		var p parser.JobParser
		switch strings.ToLower(req.Source) {
		case "hh":
			p = parser.NewHHParser(nil, keyword, pages, parser.HHFilters{
				Experience:     req.Experience,
				WorkFormat:     req.WorkFormat,
				Salary:         req.Salary,
				CurrencyCode:   req.CurrencyCode,
				OnlyWithSalary: req.OnlyWithSalary,
				SearchPeriod:   req.SearchPeriod,
				OrderBy:        req.OrderBy,
			})
		default:
			p = parser.NewHabrParser(nil, keyword)
		}
		svc := service.NewJobService(repo, p, ext)

		go func() {
			defer func() {
				fetchMu.Lock()
				fetching = false
				fetchMu.Unlock()
			}()
			log.Printf("fetch started (keyword=%q)", keyword)
			if err := svc.FetchAndStoreJobs(); err != nil {
				log.Printf("fetch error: %v", err)
			} else {
				log.Printf("fetch completed (keyword=%q)", keyword)
			}
		}()

		writeJSON(w, http.StatusAccepted, statusResponse{"accepted", "fetch started for keyword: " + keyword})
	})

	// ── GET /fetch/status ─────────────────────────────────────────
	mux.HandleFunc("GET /fetch/status", func(w http.ResponseWriter, r *http.Request) {
		fetchMu.Lock()
		busy := fetching
		fetchMu.Unlock()
		if busy {
			writeJSON(w, http.StatusOK, statusResponse{"busy", "fetch in progress"})
		} else {
			writeJSON(w, http.StatusOK, statusResponse{"idle", "no fetch running"})
		}
	})

	// ── Static: serve web/ directory ─────────────────────────────
	mux.Handle("/", http.FileServer(http.Dir("web")))

	// ── CORS middleware (dev convenience) ─────────────────────────
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		mux.ServeHTTP(w, r)
	})

	log.Printf("job-intel server listening on %s", addr)
	log.Printf("open http://localhost%s in your browser", addr)
	if err := http.ListenAndServe(addr, handler); err != nil {
		log.Fatalf("server: %v", err)
	}
}
