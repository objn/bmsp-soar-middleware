package apidocs

import (
	"embed"
	"net/http"
)

//go:embed index.html
var indexHTML []byte

//go:embed openapi.json
var specification []byte

//go:embed assets/*
var assets embed.FS

// New serves the specification and self-hosted ReDoc assets from the Go binary.
func New() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/apidocs/", "/apidocs/index.html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(indexHTML)
		case "/apidocs/openapi.json":
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_, _ = w.Write(specification)
		case "/apidocs/redoc.standalone.js":
			http.ServeFileFS(w, r, assets, "assets/redoc.standalone.js")
		case "/apidocs/LICENSE.redoc":
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			http.ServeFileFS(w, r, assets, "assets/LICENSE.redoc")
		default:
			http.NotFound(w, r)
		}
	})
}
