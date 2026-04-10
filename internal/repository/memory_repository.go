package repository

import (
	"sync"

	"job-intel/internal/domain"
)

// MemoryJobRepository is a thread-safe in-memory implementation of JobRepository.
// It is intended for development and testing; data does not survive process restart.
type MemoryJobRepository struct {
	// mu guards all access to jobs. A RWMutex is used so concurrent reads
	// (List calls) do not block each other — only writes (Save calls) require
	// exclusive access.
	mu   sync.RWMutex
	jobs []domain.Job
}

// NewMemoryJobRepository returns an empty, ready-to-use MemoryJobRepository.
func NewMemoryJobRepository() *MemoryJobRepository {
	return &MemoryJobRepository{}
}

// Save appends job to the in-memory store.
// It acquires an exclusive write lock so concurrent saves do not race.
func (r *MemoryJobRepository) Save(job domain.Job) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.jobs = append(r.jobs, job)
	return nil
}

// List returns a snapshot of all stored jobs.
// A shallow copy of the slice is returned so callers cannot mutate the
// internal slice through the returned value. The read lock allows multiple
// concurrent List calls to proceed without blocking each other.
func (r *MemoryJobRepository) List() ([]domain.Job, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	snapshot := make([]domain.Job, len(r.jobs))
	copy(snapshot, r.jobs)
	return snapshot, nil
}
