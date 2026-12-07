package main

import (
	"embed"
	"fmt"
	"io/fs"
	"log"
	"os"

	"shareme/backend/internal/buildinfo"
	"shareme/backend/internal/desktopapp"
	"shareme/backend/internal/frontendassets"
	"shareme/backend/internal/updater"
)

//go:embed all:frontend
var embeddedFrontendAssets embed.FS

func main() {
	if handled, code := updater.TryRunApply(os.Args); handled {
		os.Exit(code)
	}
	if len(os.Args) > 1 && os.Args[1] == "--version" {
		fmt.Println(buildinfo.Version)
		return
	}
	frontendAssets, err := selectFrontendAssets(embeddedFrontendAssets)
	if err != nil {
		log.Fatal(err)
	}
	if err := desktopapp.Run(frontendAssets); err != nil {
		log.Fatal(err)
	}
}

func selectFrontendAssets(assetFS fs.FS) (fs.FS, error) {
	return frontendassets.Select(assetFS)
}
