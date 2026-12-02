package router

import (
	"net/http"
	"net/http/httptest"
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
