package service

import "job-intel/internal/domain"

// jobRepository is the subset of persistence behaviour JobService requires.
type jobRepository interface {
	Save(job domain.Job) error
	List() ([]domain.Job, error)
}

// jobParser is the subset of parsing behaviour JobService requires.
type jobParser interface {
	Parse() ([]domain.Job, error)
}

// skillExtractor is the subset of analysis behaviour JobService requires.
type skillExtractor interface {
	Extract(description string) []string
}

// JobService orchestrates job collection: it drives a parser to fetch
// vacancies, enriches them with extracted skills, and persists them.
type JobService struct {
	repo      jobRepository
	parser    jobParser
	extractor skillExtractor
}

// NewJobService constructs a JobService with the provided dependencies.
func NewJobService(repo jobRepository, parser jobParser, extractor skillExtractor) *JobService {
	return &JobService{repo: repo, parser: parser, extractor: extractor}
}

// FetchAndStoreJobs fetches vacancies from the configured parser, deduplicates
// them against what is already in the repository, and persists any new ones.
//
// Workflow:
//  1. Load the existing fingerprint set from the repository so we can detect
//     duplicates without touching the storage layer for every incoming job.
//  2. Ask the parser to fetch and parse the remote source.
//  3. For each parsed job, skip it when its Fingerprint already appears in the
//     known set; otherwise save it and mark its fingerprint as seen so that
//     duplicates within the same batch are also skipped.
//
// Errors from the parser or repository are returned immediately; no retries
// or partial-success semantics are applied at this stage.
func (s *JobService) FetchAndStoreJobs() error {
	existing, err := s.repo.List()
	if err != nil {
		return err
	}

	seen := make(map[string]struct{}, len(existing))
	for _, j := range existing {
		seen[j.Fingerprint] = struct{}{}
	}

	jobs, err := s.parser.Parse()
	if err != nil {
		return err
	}

	for _, job := range jobs {
		if _, isDuplicate := seen[job.Fingerprint]; isDuplicate {
			continue
		}
		// Populate Skills before persisting. Description may be empty when
		// the parser only fetched the listing page (no detail page yet);
		// Extract handles that gracefully by returning an empty slice.
		if len(job.Skills) == 0 {
			job.Skills = s.extractor.Extract(job.Description)
		}
		if err := s.repo.Save(job); err != nil {
			return err
		}
		seen[job.Fingerprint] = struct{}{}
	}

	return nil
}
