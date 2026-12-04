// Package buildinfo exposes build-time identity injected via ldflags.
package buildinfo

// Version is injected at build time with
// -X shareme/backend/internal/buildinfo.Version=<tag>; local builds keep "dev".
var Version = "dev"
