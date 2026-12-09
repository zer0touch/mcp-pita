// Package ui embeds and serves the mcp-pita web application assets.
package ui

import (
	"bytes"
	"embed"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"path/filepath"
	"strings"
	"time"
)

//go:embed static/*
var staticFS embed.FS

var contentTypes = map[string]string{
	".html": "text/html; charset=utf-8",
	".css":  "text/css; charset=utf-8",
	".js":   "application/javascript; charset=utf-8",
	".json": "application/json; charset=utf-8",
	".svg":  "image/svg+xml",
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".ico":  "image/x-icon",
	".txt":  "text/plain; charset=utf-8",
}

// Handler returns an http.Handler serving the embedded SPA static assets with
// clean fallback to index.html for unknown non-API routes.
func Handler() http.Handler {
	sub, err := fs.Sub(staticFS, "static")
	if err != nil {
		panic("ui: failed to access embedded static directory: " + err.Error())
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		cleanPath := path.Clean("/" + r.URL.Path)
		if cleanPath == "/api" || strings.HasPrefix(cleanPath, "/api/") ||
			cleanPath == "/mcp" || strings.HasPrefix(cleanPath, "/mcp/") {
			http.NotFound(w, r)
			return
		}

		rel := strings.TrimPrefix(cleanPath, "/")
		if rel == "" {
			rel = "index.html"
		}

		if info, statErr := fs.Stat(sub, rel); statErr == nil && !info.IsDir() {
			serveEmbeddedFile(w, r, sub, rel)
			return
		}

		// Do not disguise missing static asset files (e.g. .css/.js/.png) as HTML
		// unless the route is a clean SPA navigation path or requests HTML.
		if isStaticAssetExt(path.Ext(rel)) {
			http.NotFound(w, r)
			return
		}

		serveEmbeddedFile(w, r, sub, "index.html")
	})
}

func serveEmbeddedFile(w http.ResponseWriter, r *http.Request, fsys fs.FS, name string) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	ext := strings.ToLower(filepath.Ext(name))
	ct := contentTypes[ext]
	if ct == "" {
		ct = mime.TypeByExtension(ext)
	}
	if ct != "" {
		w.Header().Set("Content-Type", ct)
	}

	if ext == ".html" {
		w.Header().Set("Cache-Control", "no-cache")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=300")
	}

	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}

func isStaticAssetExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".css", ".js", ".mjs", ".png", ".jpg", ".jpeg", ".gif", ".svg", ".ico", ".webp", ".woff", ".woff2", ".ttf", ".map":
		return true
	default:
		return false
	}
}
