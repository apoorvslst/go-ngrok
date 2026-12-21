package config

import (
	"strings"
	"testing"
)

func TestMaskSecret(t *testing.T) {
	if got := MaskSecret(""); got != "(unset)" {
		t.Fatalf("MaskSecret(\"\") = %q", got)
	}
	if got := MaskSecret("short"); got != "***" {
		t.Fatalf("MaskSecret(\"short\") = %q", got)
	}
	got := MaskSecret("dev-admin-token")
	if strings.Contains(got, "admin") || !strings.Contains(got, "***") {
		t.Fatalf("MaskSecret leaked secret: %q", got)
	}
}

func TestMaskDSN(t *testing.T) {
	if got := MaskDSN(""); got != "(in-memory dev store)" {
		t.Fatalf("MaskDSN(\"\") = %q", got)
	}
	dsn := "postgres://apoorv:SuperSecretPass@db.internal:5432/tunnel?sslmode=disable"
	got := MaskDSN(dsn)
	if strings.Contains(got, "SuperSecretPass") {
		t.Fatalf("MaskDSN leaked password: %q", got)
	}
	if !strings.Contains(got, "apoorv:") || !strings.Contains(got, "db.internal:5432/tunnel") {
		t.Fatalf("MaskDSN dropped user/host: %q", got)
	}
}
