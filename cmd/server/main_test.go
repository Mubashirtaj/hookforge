package main

import (
	"strings"
	"testing"
)

func TestAdminPasswordFromEnvRequiresStrongSecret(t *testing.T) {
	t.Setenv(adminPasswordEnv, "")
	generated, isGenerated, err := adminPasswordFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if !isGenerated || len(generated) != minAdminPasswordLength*2 {
		t.Fatalf("unset secret did not generate a strong password: generated=%t length=%d", isGenerated, len(generated))
	}
	t.Setenv(adminPasswordEnv, strings.Repeat("x", minAdminPasswordLength-1))
	if _, _, err := adminPasswordFromEnv(); err == nil {
		t.Fatal("expected an error for a short admin password")
	}

	want := strings.Repeat("s", minAdminPasswordLength)
	t.Setenv(adminPasswordEnv, want)
	got, isGenerated, err := adminPasswordFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if isGenerated {
		t.Fatal("configured password should not be marked as generated")
	}
	if got != want {
		t.Fatal("admin password from environment was changed")
	}
}
