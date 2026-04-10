package analyzer

import (
	"sort"

	"job-intel/internal/domain"
)

// CountSkills tallies how many jobs mention each skill.
// It iterates over every job's Skills slice and increments a counter per skill.
// Jobs with no skills (empty slice) are skipped silently.
func CountSkills(jobs []domain.Job) map[string]int {
	counts := make(map[string]int)
	for _, job := range jobs {
		for _, skill := range job.Skills {
			counts[skill]++
		}
	}
	return counts
}

// TopSkills returns the top N skills by frequency in descending order.
// If limit is greater than the number of distinct skills, all skills are
// returned. Ties are broken alphabetically so the output is deterministic.
func TopSkills(stats map[string]int, limit int) []string {
	type entry struct {
		skill string
		count int
	}

	entries := make([]entry, 0, len(stats))
	for skill, count := range stats {
		entries = append(entries, entry{skill, count})
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].count != entries[j].count {
			return entries[i].count > entries[j].count // higher count first
		}
		return entries[i].skill < entries[j].skill // alphabetical on ties
	})

	if limit > len(entries) {
		limit = len(entries)
	}

	top := make([]string, limit)
	for i := range top {
		top[i] = entries[i].skill
	}
	return top
}
