package repository

import "job-intel/internal/domain"

// JobRepository defines persistence operations for job vacancies.
// Implementations must be safe for concurrent use.
type JobRepository interface {
	// Save stores a single job vacancy.
	// Returns an error if the vacancy could not be persisted.
	Save(job domain.Job) error

	// List returns all stored job vacancies.
	// Returns an empty slice (not nil) when no vacancies are stored.
	List() ([]domain.Job, error)
}
