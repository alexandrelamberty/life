package main

import (
	"net/http"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"life/app/services"
	"life/core/render"
)

// assetHandler serves the frontend and two paths of the app's own:
// /highlight.css, the code highlighting stylesheet for both themes, and
// /attachment/<id>, reserved for attachments (section 13): not found until
// attachments exist (M5 phase F).
func assetHandler(_ *services.App) http.Handler {
	files := application.AssetFileServerFS(assets)
	highlight, err := render.ThemedCSS("github", "github-dark", `:root[data-theme="dark"]`)
	if err != nil {
		highlight = ""
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/highlight.css":
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
			w.Write([]byte(highlight))
		case strings.HasPrefix(r.URL.Path, "/attachment/"):
			http.NotFound(w, r)
		default:
			files.ServeHTTP(w, r)
		}
	})
}
