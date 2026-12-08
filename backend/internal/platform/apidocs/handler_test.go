package apidocs

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSelfHostedReDoc(t *testing.T) {
	handler := New()
	for _, path := range []string{"/apidocs/", "/apidocs/index.html"} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("documentation page unavailable: %s (%d)", path, w.Code)
		}
		html := w.Body.String()
		if !strings.Contains(html, "import { init } from './redoc.standalone.js'") || !strings.Contains(html, "init('./openapi.json'") || strings.Contains(html, "SwaggerUI") || strings.Contains(html, "https://") {
			t.Fatal("documentation must load ReDoc and its spec locally")
		}
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/apidocs/redoc.standalone.js", nil))
	if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Type"), "javascript") || w.Body.Len() < 100000 {
		t.Fatal("embedded ReDoc module is unavailable")
	}
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/apidocs/openapi.json", nil))
	var spec struct {
		OpenAPI string                     `json:"openapi"`
		Paths   map[string]json.RawMessage `json:"paths"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &spec) != nil || spec.OpenAPI != "3.0.3" || len(spec.Paths) == 0 {
		t.Fatal("OpenAPI reference unavailable")
	}
	for _, path := range []string{"/apidocs/swagger-ui.css", "/apidocs/swagger-ui-bundle.js", "/apidocs/missing.js"} {
		w = httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != 404 {
			t.Fatalf("unexpected documentation asset served: %s", path)
		}
	}
}
