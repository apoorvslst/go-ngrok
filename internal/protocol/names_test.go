package protocol

import (
	"regexp"
	"testing"
)

func TestGenerateRandomSubdomain(t *testing.T) {
	// check if any string is valid or not based on our rules i.e all snall
	validDNS := regexp.MustCompile(`^[a-z0-9-]{3,30}$`)
	seen := make(map[string]bool)

	for i := 0; i < 500; i++ {
		name := GenerateRandomSubdomain()
		if !validDNS.MatchString(name) {
			// fatalf is formatted message which means it does OS.exit(1) and stops program but be4 stoppin prints error msg to userand closes all things   
			t.Fatalf("generated invalid subdomain %q: must match ^[a-z0-9-]{3,30}$", name)
		}
		seen[name] = true
	}

	if len(seen) < 20 {
		t.Errorf("expected diverse random names, got only %d unique names in 500 runs", len(seen))
	}
}