package parser

import "job-intel/internal/domain"

// JobParser defines the contract for fetching and parsing job vacancies
// from an external source. Each implementation targets a specific platform
// (e.g. Habr Career, HeadHunter) and is responsible for fetching HTML,
// extracting vacancy data, and mapping it to the domain model.
type JobParser interface {
	// Parse fetches vacancies from the source platform and returns them
	// as a slice of domain.Job. Returns an error if the source is
	// unreachable or the response cannot be parsed.
	Parse() ([]domain.Job, error)
}
