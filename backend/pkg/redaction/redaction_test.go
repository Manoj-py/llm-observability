package redaction

import (
	"strings"
	"testing"
)

func TestRedact(t *testing.T) {
	in := "Contact john.doe@example.com or +1 415-555-2671. SSN 123-45-6789, card 4111 1111 1111 1111, ip 192.168.0.1."
	out := Redact(in)

	for _, leaked := range []string{
		"john.doe@example.com", "415-555-2671", "123-45-6789", "4111 1111 1111 1111", "192.168.0.1",
	} {
		if strings.Contains(out, leaked) {
			t.Errorf("PII leaked: %q still present in %q", leaked, out)
		}
	}
	for _, marker := range []string{
		"[REDACTED_EMAIL]", "[REDACTED_PHONE]", "[REDACTED_SSN]", "[REDACTED_CC]", "[REDACTED_IP]",
	} {
		if !strings.Contains(out, marker) {
			t.Errorf("expected %s in redacted output: %q", marker, out)
		}
	}
}

func TestRedact_LeavesCleanTextAlone(t *testing.T) {
	in := "The capital of France is Paris, population about 2.1 million."
	if out := Redact(in); out != in {
		t.Errorf("clean text changed: %q -> %q", in, out)
	}
}
