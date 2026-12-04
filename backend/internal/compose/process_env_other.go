//go:build !windows

package compose

// sanitizeProcessEnv is a no-op outside Windows: POSIX environment variable
// names cannot be empty, so the drive pseudo entries removed on Windows cannot
// occur here.
func sanitizeProcessEnv() error {
	return nil
}
