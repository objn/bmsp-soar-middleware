package apidocs

import (
	_ "embed"
	"net/http"

	swaggerFiles "github.com/swaggo/files/v2"
)

//go:embed index.html
var indexHTML []byte

//go:embed openapi.json
var specification []byte

// New serves the specification and Swagger UI assets from the Go binary.
func New() http.Handler {
	assets := http.StripPrefix("/docs/", http.FileServer(http.FS(swaggerFiles.FS)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/docs/", "/docs/index.html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(indexHTML)
		case "/docs/openapi.json":
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_, _ = w.Write(specification)
		default:
			assets.ServeHTTP(w, r)
		}
	})
}
