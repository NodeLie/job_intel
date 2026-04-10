package parser

import (
	"crypto/sha256"
	"fmt"
)

// fingerprint produces a short deterministic hash from the three fields
// that uniquely identify a vacancy. SHA-256 is used for uniformity;
// only the first 16 hex chars are kept to keep values compact.
func fingerprint(title, company, url string) string {
	h := sha256.Sum256([]byte(title + "|" + company + "|" + url))
	return fmt.Sprintf("%x", h[:8]) // 8 bytes → 16 hex chars
}