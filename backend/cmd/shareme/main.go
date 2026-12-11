package main

import (
	"fmt"
	"log"
	"os"

	"shareme/backend/internal/buildinfo"
	"shareme/backend/internal/desktopapp"
	"shareme/backend/internal/updater"
)

func main() {
	if handled, code := updater.TryRunApply(os.Args); handled {
		os.Exit(code)
	}
	if len(os.Args) > 1 && os.Args[1] == "--version" {
		fmt.Println(buildinfo.Version)
		return
	}
	if err := desktopapp.Run(); err != nil {
		log.Fatal(err)
	}
}
