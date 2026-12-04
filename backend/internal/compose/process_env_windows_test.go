//go:build windows

package compose

import (
	"os"
	"strings"
	"testing"
)

func TestSanitizeProcessEnvRemovesDriveVariables(t *testing.T) {
	if err := os.Setenv("=Z:", `Z:\probe`); err != nil {
		t.Fatalf("set drive pseudo variable: %v", err)
	}
	t.Cleanup(func() { _ = os.Unsetenv("=Z:") })
	t.Setenv("SHAREME_SANITIZE_KEEP", "keep")

	present := false
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "=Z:=") {
			present = true
			break
		}
	}
	if !present {
		t.Fatal("precondition failed: =Z: drive pseudo variable not visible in os.Environ")
	}

	if err := sanitizeProcessEnv(); err != nil {
		t.Fatalf("sanitizeProcessEnv: %v", err)
	}

	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "=Z:=") {
			t.Fatalf("drive pseudo variable survived sanitize: %q", entry)
		}
	}
	if value, ok := os.LookupEnv("SHAREME_SANITIZE_KEEP"); !ok || value != "keep" {
		t.Fatalf("regular variable not preserved: value=%q present=%v", value, ok)
	}
	if err := sanitizeProcessEnv(); err != nil {
		t.Fatalf("second sanitize run: %v", err)
	}
}
