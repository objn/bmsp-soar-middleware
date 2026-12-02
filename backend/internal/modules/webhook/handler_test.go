package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type testStore struct {
	endpoint Endpoint
	hash     string
	err      error
	sample   Sample
	created  CreateRequest
}

func (s *testStore) SaveSample(_ context.Context, _ string, method, contentType string, body []byte, _ string) error {
	s.sample = Sample{Method: method, ContentType: contentType, Body: string(body)}
	return s.err
}
func (s *testStore) GetSample(context.Context, string) (Sample, error) { return Sample{}, ErrNoSample }

func (s *testStore) List(context.Context) ([]Endpoint, error) { return []Endpoint{s.endpoint}, s.err }
func (s *testStore) Create(_ context.Context, input CreateRequest, hash string) (Endpoint, error) {
	s.hash = hash
	s.created = input
	return s.endpoint, s.err
}
func (s *testStore) FindByToken(_ context.Context, token, legacyHash string) (Endpoint, error) {
	if s.err != nil {
		return Endpoint{}, s.err
	}
	if token != s.hash && legacyHash != s.hash {
		return Endpoint{}, ErrToken
	}
	return s.endpoint, nil
}
func (s *testStore) Update(context.Context, string, UpdateRequest) (Endpoint, error) {
	return s.endpoint, s.err
}
func (s *testStore) Delete(context.Context, string) error { return s.err }

func TestReceiveTokenAndPayload(t *testing.T) {
	token := strings.Repeat("a", 64)
	type delivery struct{ method, body, contentType, query string }
	deliveries := make(chan delivery, 1)
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		deliveries <- delivery{r.Method, string(body), r.Header.Get("Content-Type"), r.URL.RawQuery}
		w.WriteHeader(202)
	}))
	defer target.Close()
	store := &testStore{endpoint: Endpoint{DestinationURL: target.URL}, hash: tokenHash(token)}
	h := NewHandler(NewService(store))
	for _, tc := range []struct {
		name, method, path, body string
		status                   int
	}{
		{"missing GET token", "GET", "/webhook?event=test", "", 400},
		{"missing POST token", "POST", "/webhook", `{"token":"` + token + `"}`, 400},
		{"empty token", "GET", "/webhook?token=", "", 400},
		{"duplicate token", "GET", "/webhook?token=" + token + "&token=" + token, "", 400},
		{"invalid token", "GET", "/webhook?token=wrong", "", 401},
		{"unknown token", "POST", "/webhook?token=" + strings.Repeat("b", 64), "test", 401},
		{"GET fields around token", "GET", "/webhook?event=test&token=" + token + "&tag=a&tag=b&message=hello%20world", "", 200},
		{"POST raw bytes", "POST", "/webhook?token=" + token + "&ignored=query", "raw payload\n", 200},
		{"empty POST", "POST", "/webhook?token=" + token, "", 200},
		{"oversize POST", "POST", "/webhook?token=" + token, strings.Repeat("x", maxBodyBytes+1), 413},
		{"malformed query", "GET", "/webhook?token=" + token + "&message=%zz", "", 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			r.Header.Set("Content-Type", "text/plain")
			w := httptest.NewRecorder()
			h.Receive(w, r)
			if w.Code != tc.status {
				t.Fatalf("got %d %s", w.Code, w.Body.String())
			}
			if strings.Contains(w.Body.String(), token) {
				t.Fatal("token leaked in response")
			}
			if tc.status != 200 {
				select {
				case <-deliveries:
					t.Fatal("rejected request was forwarded")
				default:
				}
				return
			}
			d := <-deliveries
			if d.method != "POST" || d.query != "" {
				t.Fatalf("wrong outgoing request: %+v", d)
			}
			if tc.method == "POST" {
				if d.body != tc.body || d.contentType != "text/plain" {
					t.Fatal("POST body/content type changed")
				}
			} else {
				var payload map[string]any
				if json.Unmarshal([]byte(d.body), &payload) != nil {
					t.Fatal("GET payload is not JSON")
				}
				if _, exists := payload["token"]; exists {
					t.Fatal("token forwarded in payload")
				}
				if payload["event"] != "test" || payload["message"] != "hello world" || len(payload["tag"].([]any)) != 2 || d.contentType != "application/json" {
					t.Fatalf("wrong GET payload: %s", d.body)
				}
			}
		})
	}
}

func TestForwardFailureAndDatabaseFailure(t *testing.T) {
	token := strings.Repeat("a", 64)
	for _, status := range []int{302, 500} {
		target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Location", "/retry")
			w.WriteHeader(status)
		}))
		h := NewHandler(NewService(&testStore{endpoint: Endpoint{DestinationURL: target.URL}, hash: tokenHash(token)}))
		w := httptest.NewRecorder()
		h.Receive(w, httptest.NewRequest("GET", "/webhook?token="+token, nil))
		target.Close()
		if w.Code != 502 {
			t.Fatalf("expected forwarding failure, got %d", w.Code)
		}
	}
	h := NewHandler(NewService(&testStore{err: errors.New("secret database details")}))
	w := httptest.NewRecorder()
	h.Receive(w, httptest.NewRequest("GET", "/webhook?token="+token, nil))
	if w.Code != 503 || strings.Contains(w.Body.String(), "secret") {
		t.Fatal("database failure leaked or wrong status")
	}
}

func TestCreateUsesTokenDirectlyAndValidatesDestination(t *testing.T) {
	token := strings.Repeat("a", 64)
	store := &testStore{}
	s := NewService(store)
	if _, err := s.Create(context.Background(), CreateRequest{Name: "Test", DestinationURL: "https://example.com/events", Token: token}); err != nil {
		t.Fatal(err)
	}
	if store.hash != token {
		t.Fatal("the stored route identifier must be the token itself")
	}
	for _, destination := range []string{"file:///tmp/test", "ftp://example.com", "https://user:password@example.com", "http://", "https://example.com/#fragment"} {
		if _, err := s.Create(context.Background(), CreateRequest{Name: "Test", DestinationURL: destination, Token: token}); !errors.Is(err, ErrInvalid) {
			t.Fatalf("accepted invalid destination: %s", destination)
		}
	}
}
