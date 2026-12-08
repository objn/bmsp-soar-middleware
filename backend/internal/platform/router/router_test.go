package router

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// TestDockerHealthcheck covers the endpoint used by the Dockerfile HEALTHCHECK.
func TestDockerHealthcheck(t *testing.T) {
	handler := New(nil, nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/health", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}
	if strings.TrimSpace(recorder.Body.String()) != `{"status":"ok"}` {
		t.Fatalf("unexpected health response: %s", recorder.Body.String())
	}
}

func TestAPIDocsRoutes(t *testing.T) {
	handler := New(nil, nil)
	for _, path := range []string{"/apidocs/", "/apidocs/index.html", "/apidocs/openapi.json", "/apidocs/redoc.standalone.js"} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("%s: got %d", path, w.Code)
		}
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/apidocs", nil))
	if w.Code != http.StatusMovedPermanently {
		t.Fatalf("missing slash redirect: %d", w.Code)
	}
	location, err := url.Parse(w.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	for _, base := range []string{"https://example.com/apidocs", "https://example.com/mid/api/apidocs"} {
		parsed, _ := url.Parse(base)
		if got := parsed.ResolveReference(location).String(); got != base+"/" {
			t.Fatalf("redirect lost proxy prefix: %s", got)
		}
	}
	for _, path := range []string{"/docs", "/docs/", "/docs/openapi.json"} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusNotFound {
			t.Fatalf("legacy route still registered: %s", path)
		}
	}
}
