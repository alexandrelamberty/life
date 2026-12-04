// The M2 mobile spike app (decision 0019): one screen that opens the local
// database and syncs once with lifed. Throwaway; M6 builds the real app.
package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := application.New(application.Options{
		Name:        "life-spike",
		Description: "Life Suite mobile spike",
		Services:    []application.Service{application.NewService(&SpikeService{})},
		Assets:      application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
	})
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  "life-spike",
		Width:  480,
		Height: 640,
		URL:    "/",
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
