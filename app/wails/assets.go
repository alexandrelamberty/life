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
// /attachment/<id>, attached files (section 13, decision 0032), and
// /sharefile/<share>/<path>, files of the network shares (decision 0076),
// and /appicon/<desktop file ID>, the applications' icons (decision 0096),
// and /favicon/<host>, the sites' icons for bookmarks (decision 0114).
func assetHandler(svc *services.App) http.Handler {
	attachments := svc.AttachmentHandler()
	shareFiles := svc.ShareFileHandler()
	appIcons := svc.AppIconHandler()
	favicons := svc.FaviconHandler()
	previews := svc.PreviewHandler()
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
			attachments.ServeHTTP(w, r)
		case strings.HasPrefix(r.URL.Path, "/sharefile/"):
			shareFiles.ServeHTTP(w, r)
		case strings.HasPrefix(r.URL.Path, services.AppIconPrefix):
			appIcons.ServeHTTP(w, r)
		case strings.HasPrefix(r.URL.Path, services.FaviconPrefix):
			favicons.ServeHTTP(w, r)
		case strings.HasPrefix(r.URL.Path, services.PreviewPrefix):
			previews.ServeHTTP(w, r)
		default:
			files.ServeHTTP(w, r)
		}
	})
}
