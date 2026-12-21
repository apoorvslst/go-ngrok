package protocol

import (
	"regexp"
	"testing"
)

func TestGenerateRandomSubdomain(t *testing.T) {
	pattern := regexp.MustCompile(`^[a-z]+-[a-z]+-[0-9]{2}$`)
	seen := make(map[string]struct{})

	for i := 0; i < 200; i++ {
		sub := GenerateRandomSubdomain()
		if !pattern.MatchString(sub) {
			t.Fatalf("generated subdomain %q does not match expected format", sub)
		}
		if len(sub) < 3 || len(sub) > 30 {
			t.Fatalf("generated subdomain %q length %d out of [3,30]", sub, len(sub))
		}
		seen[sub] = struct{}{}
	}

	if len(seen) < 50 {
		t.Fatalf("expected high variety of random subdomains, got only %d unique", len(seen))
	}
}
