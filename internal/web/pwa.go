package web

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed pwa/*
var pwaAssets embed.FS

// PWAAsset serves only the small, public install assets. No user or API data is cached here.
func PWAAsset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var name, contentType string
	switch r.URL.Path {
	case "/manifest.webmanifest":
		name, contentType = "pwa/manifest.webmanifest", "application/manifest+json; charset=utf-8"
	case "/service-worker.js":
		name, contentType = "pwa/service-worker.js", "application/javascript; charset=utf-8"
	case "/pwa/icon.svg":
		name, contentType = "pwa/icon.svg", "image/svg+xml"
	default:
		http.NotFound(w, r)
		return
	}
	data, err := fs.ReadFile(pwaAssets, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if name == "pwa/service-worker.js" {
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Service-Worker-Allowed", "/")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=3600")
	}
	if r.Method == http.MethodGet {
		_, _ = w.Write(data)
	}
}
