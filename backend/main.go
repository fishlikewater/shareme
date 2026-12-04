package main

import (
	"embed"
	"io/fs"
	"log"

	"shareme/backend/internal/desktopapp"
	"shareme/backend/internal/frontendassets"
)

//go:embed all:frontend
var embeddedFrontendAssets embed.FS

func main() {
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
