//go:build windows

package desktopapp

import "testing"

func TestRevealCommandLineQuotesPath(t *testing.T) {
	got := revealCommandLine(`C:\Users\fishl\Downloads\报告 2026.pdf`)
	want := `explorer.exe /select,"C:\Users\fishl\Downloads\报告 2026.pdf"`
	if got != want {
		t.Fatalf("revealCommandLine = %q, want %q", got, want)
	}
}
