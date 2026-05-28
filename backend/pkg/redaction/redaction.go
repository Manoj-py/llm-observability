// Package redaction scrubs common PII from free text before it is persisted.
// It runs in the ingestion worker so previews stored in the observability DB do
// not retain emails, phone numbers, cards, SSNs, or IPs.
//
// This is intentionally regex-based and conservative: it favors catching the
// common formats over exhaustive coverage. A production system would layer in a
// named-entity model and make rules configurable.
package redaction

import "regexp"

type rule struct {
	name string
	re   *regexp.Regexp
	repl string
}

// Order matters: more specific patterns (SSN, card) run before looser ones
// (phone) so they aren't partially consumed.
var rules = []rule{
	{"email", regexp.MustCompile(`[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}`), "[REDACTED_EMAIL]"},
	{"ssn", regexp.MustCompile(`\b\d{3}-\d{2}-\d{4}\b`), "[REDACTED_SSN]"},
	{"credit_card", regexp.MustCompile(`\b(?:\d[ -]?){13,16}\b`), "[REDACTED_CC]"},
	{"phone", regexp.MustCompile(`(?:\+?\d{1,3}[\s.-]?)?(?:\(\d{3}\)|\d{3})[\s.-]?\d{3}[\s.-]?\d{4}`), "[REDACTED_PHONE]"},
	{"ip", regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`), "[REDACTED_IP]"},
}

// Redact returns s with recognized PII replaced by typed placeholders.
func Redact(s string) string {
	for _, r := range rules {
		s = r.re.ReplaceAllString(s, r.repl)
	}
	return s
}
