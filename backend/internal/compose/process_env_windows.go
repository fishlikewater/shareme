//go:build windows

package compose

import (
	"fmt"
	"os"
	"strings"
)

// sanitizeProcessEnv removes Windows pseudo environment entries whose names
// start with '=' — cmd.exe creates these drive-current-directory variables
// (e.g. "=D:=D:\work") whenever the working directory crosses drives. The ioc
// environment bootstrap parses an empty name from such entries and fails
// startup with an opaque error.
func sanitizeProcessEnv() error {
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "=") {
			continue
		}
		name, _, ok := strings.Cut(entry[1:], "=")
		if !ok {
			continue
		}
		if err := os.Unsetenv("=" + name); err != nil {
			return fmt.Errorf("unset %q: %w", "="+name, err)
		}
	}
	return nil
}
