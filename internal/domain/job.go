package domain

import "time"

// Level represents the seniority level required for a job position.
type Level string

const (
	LevelJunior Level = "junior"
	LevelMiddle Level = "middle"
	LevelSenior Level = "senior"
)

// Source identifies the platform a vacancy was collected from.
type Source string

const (
	SourceHabr     Source = "habr"
	SourceHH       Source = "hh"
	SourceLinkedIn Source = "linkedin"
)

// Salary holds the compensation range and its currency.
// All three fields belong together — separating them would make it
// possible to have a currency without a range or vice versa.
type Salary struct {
	// Min is the lower bound of the salary range.
	Min int

	// Max is the upper bound of the salary range.
	Max int

	// Currency is the ISO 4217 currency code (e.g. "RUB", "USD", "EUR").
	Currency string
}

// Job represents a single job vacancy collected from an external platform.
type Job struct {
	// ID is the internal unique identifier assigned at collection time.
	ID string

	// SourceID is the vacancy's native ID on the originating platform.
	// Together with Source it forms a unique external key.
	SourceID string

	// Title is the job position name (e.g. "Backend Developer").
	Title string

	// Company is the name of the hiring company.
	Company string

	// Salary is the compensation range. Nil means salary was not specified.
	Salary *Salary

	// Description is the full text of the job posting.
	Description string

	// Skills is the list of required or mentioned technologies and skills.
	Skills []string

	// Level is the seniority level required for the position.
	Level Level

	// Source identifies which platform the vacancy was collected from.
	Source Source

	// URL is the direct link to the original job posting.
	URL string

	// Fingerprint is a deterministic hash used for deduplication.
	// Computed from normalized Title, Company, and URL.
	// Two jobs with the same Fingerprint are considered duplicates.
	Fingerprint string

	// PostedAt is when the vacancy was published on the source platform.
	// Nil when the source does not expose a posting date.
	PostedAt *time.Time

	// CollectedAt is when the vacancy was fetched by this application.
	CollectedAt time.Time
}
