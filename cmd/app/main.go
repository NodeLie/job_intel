package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"job-intel/internal/analyzer"
	"job-intel/internal/parser"
	"job-intel/internal/repository"
	"job-intel/internal/service"
)

func main() {
	source         := flag.String("source", "habr", "vacancy source: habr | hh")
	keyword        := flag.String("keyword", "Go", "search keyword")
	pages          := flag.Int("pages", 1, "number of listing pages to fetch (hh only)")
	experience     := flag.String("experience", "", "hh: experience level — noExperience|between1And3|between3And6|moreThan6")
	workFormat     := flag.String("work-format", "", "hh: work format — REMOTE|ONSITE|HYBRID")
	salary         := flag.Int("salary", 0, "hh: minimum salary filter (0 = any)")
	currency       := flag.String("currency", "RUR", "hh: salary currency — RUR|USD|EUR")
	onlyWithSalary := flag.Bool("only-with-salary", false, "hh: return only vacancies with stated salary")
	searchPeriod   := flag.Int("search-period", 0, "hh: search period in days — 0=all|1|3|7|14|30")
	orderBy        := flag.String("order-by", "", "hh: sort order — relevance|publication_time|salary_desc|salary_asc")
	flag.Parse()

	// Wire up dependencies.
	repo := repository.NewMemoryJobRepository()
	ext := analyzer.NewSkillExtractor()

	var p parser.JobParser
	switch strings.ToLower(*source) {
	case "hh":
		p = parser.NewHHParser(nil, *keyword, *pages, parser.HHFilters{
			Experience:     *experience,
			WorkFormat:     *workFormat,
			Salary:         *salary,
			CurrencyCode:   *currency,
			OnlyWithSalary: *onlyWithSalary,
			SearchPeriod:   *searchPeriod,
			OrderBy:        *orderBy,
		})
	default:
		p = parser.NewHabrParser(nil, *keyword)
	}

	svc := service.NewJobService(repo, p, ext)

	// Fetch, enrich with skills, deduplicate, and persist.
	fmt.Printf("Fetching jobs from %s (keyword=%q)...\n", *source, *keyword)
	if err := svc.FetchAndStoreJobs(); err != nil {
		fmt.Fprintf(os.Stderr, "error: fetch failed: %v\n", err)
		os.Exit(1)
	}

	// Retrieve persisted jobs (Skills are already populated by the service).
	jobs, err := repo.List()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: list failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Collected %d jobs.\n\n", len(jobs))

	// --- Skill statistics ---

	stats := analyzer.CountSkills(jobs)
	top := analyzer.TopSkills(stats, 10)

	fmt.Println("=== Top 10 Skills ===")
	for i, skill := range top {
		fmt.Printf("  %2d. %-20s %d jobs\n", i+1, skill, stats[skill])
	}
	fmt.Println()

	// --- Job listing ---

	fmt.Println("=== Jobs ===")
	for _, job := range jobs {
		fmt.Printf("Title:   %s\n", job.Title)
		fmt.Printf("Company: %s\n", job.Company)
		fmt.Printf("URL:     %s\n", job.URL)
		if len(job.Skills) > 0 {
			fmt.Printf("Skills:  %s\n", strings.Join(job.Skills, ", "))
		} else {
			fmt.Println("Skills:  —")
		}
		fmt.Println()
	}
}
