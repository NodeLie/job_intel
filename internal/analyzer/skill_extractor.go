package analyzer

import (
	"strings"
)

// knownSkills is the vocabulary this extractor recognises.
// Each entry is lowercase; the extractor normalises the input before matching.
//
// Expanding this list is the simplest way to improve coverage. For more
// accurate extraction consider whole-word matching, an NLP tokeniser, or
// delegating to an LLM that can infer skills from context rather than just
// keyword presence.
var knownSkills = []string{
	"go", "golang",
	"python", "java", "javascript", "typescript",
	"rust", "c++", "c#", "php", "ruby",
	"kafka", "rabbitmq", "nats",
	"redis", "memcached",
	"postgres", "postgresql", "mysql", "mongodb", "clickhouse",
	"docker", "kubernetes", "k8s",
	"grpc", "graphql", "rest",
	"git", "linux",
	"aws", "gcp", "azure",
	"terraform", "ansible",
	"elasticsearch", "opensearch",
	"prometheus", "grafana",
}

// SkillExtractor identifies technical skills mentioned in job descriptions.
//
// This is a naive substring-match implementation: it lowercases the input
// and checks whether each entry in the known-skills vocabulary appears
// anywhere in the text. It does not understand context, so it will match
// "go" inside "ago" or "Django" will not be found unless added to the list.
//
// Future improvements:
//   - Whole-word / word-boundary matching (regexp or tokenisation) to cut
//     false positives like "go" matching inside other words.
//   - A richer, curated vocabulary or a skills taxonomy (e.g. ESCO).
//   - NLP-based entity recognition for skills not in the predefined list.
//   - LLM-based extraction to capture implicit skills and synonyms from context.
type SkillExtractor struct{}

// NewSkillExtractor returns a ready-to-use SkillExtractor.
func NewSkillExtractor() *SkillExtractor {
	return &SkillExtractor{}
}

// Extract scans description for known technical skills and returns the ones
// that are present. The result contains no duplicates and preserves the order
// in which skills appear in knownSkills. An empty slice is returned when no
// skills are found.
func (e *SkillExtractor) Extract(description string) []string {
	lower := strings.ToLower(description)

	var found []string
	for _, skill := range knownSkills {
		if strings.Contains(lower, skill) {
			found = append(found, skill)
		}
	}

	if found == nil {
		return []string{}
	}
	return found
}
