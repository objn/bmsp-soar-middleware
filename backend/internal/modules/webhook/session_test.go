package webhook

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const sessionUUID = "550e8400-e29b-41d4-a716-446655440000"

type memorySessionStore struct {
	mu           sync.Mutex
	reservations map[string]string
	sequence     int
	testStore
	sessions  map[string]WebhookSession
	templates map[string]SessionTemplate
}

func newMemorySessions(token string) *memorySessionStore {
	return &memorySessionStore{reservations: map[string]string{}, testStore: testStore{endpoint: Endpoint{ID: sessionUUID, Token: token}, hash: token}, sessions: map[string]WebhookSession{}, templates: map[string]SessionTemplate{}}
}
func (s *memorySessionStore) CreateSession(_ context.Context, key string, metadata json.RawMessage, policies ...SessionPolicy) (WebhookSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item := WebhookSession{Session: sessionUUID, TokenKey: key, Metadatas: metadata}
	if len(policies) > 0 {
		item.SessionPolicy = policies[0]
	}
	item.Status = item.state(time.Now())
	s.sessions[item.Session] = item
	return item, nil
}
func (s *memorySessionStore) GetSession(_ context.Context, key, id string) (WebhookSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.sessions[id]
	if !ok || key != "" && key != item.TokenKey {
		return WebhookSession{}, ErrSessionNotFound
	}
	return item, nil
}
func (s *memorySessionStore) ReserveSession(_ context.Context, key, id string) (WebhookSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.sessions[id]
	if !ok || item.TokenKey != key {
		return WebhookSession{}, ErrSessionNotFound
	}
	if item.state(time.Now()) != "active" {
		return WebhookSession{}, ErrSessionInactive
	}
	pending := int64(0)
	for _, owner := range s.reservations {
		if owner == id {
			pending++
		}
	}
	if item.MaxUses != nil && item.UseCount+pending >= *item.MaxUses {
		return WebhookSession{}, ErrSessionBusy
	}
	s.sequence++
	item.ReservationID = "reservation-" + strconv.Itoa(s.sequence)
	s.reservations[item.ReservationID] = id
	return item, nil
}
func (s *memorySessionStore) FinishSession(_ context.Context, id string, success bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	owner, ok := s.reservations[id]
	if !ok {
		return nil
	}
	delete(s.reservations, id)
	if success {
		item := s.sessions[owner]
		item.UseCount++
		item.Status = item.state(time.Now())
		s.sessions[owner] = item
	}
	return nil
}
func (s *memorySessionStore) ListSessions(context.Context, string) ([]WebhookSession, error) {
	return []WebhookSession{}, nil
}
func (s *memorySessionStore) DeleteSession(_ context.Context, id string) error {
	if _, ok := s.sessions[id]; !ok {
		return ErrSessionNotFound
	}
	delete(s.sessions, id)
	return nil
}
func (s *memorySessionStore) ListSessionTemplates(context.Context) ([]SessionTemplate, error) {
	items := []SessionTemplate{}
	for _, item := range s.templates {
		items = append(items, item)
	}
	return items, nil
}
func (s *memorySessionStore) SaveSessionTemplate(_ context.Context, id, name string, metadata json.RawMessage) (SessionTemplate, error) {
	if id == "" {
		id = sessionUUID
	}
	item := SessionTemplate{ID: id, Name: name, Metadatas: metadata}
	s.templates[id] = item
	return item, nil
}
func (s *memorySessionStore) DeleteSessionTemplate(_ context.Context, id string) error {
	delete(s.templates, id)
	return nil
}
func (s *memorySessionStore) SaveSampleWithSession(_ context.Context, _ string, method, contentType string, body []byte, _ string, sample *Sample) error {
	s.sample = *sample
	s.sample.Body = string(body)
	s.sample.Method = method
	s.sample.ContentType = contentType
	return nil
}

func TestRegisterSessionValidationAndDrafts(t *testing.T) {
	token := strings.Repeat("a", 32)
	store := newMemorySessions(token)
	service := NewService(store)
	handler := NewHandler(service)
	for _, tc := range []struct {
		body, path string
		status     int
	}{
		{`{"metadatas":{"nested":{"ids":[1,true]}}}`, "?token=" + token, 201},
		{`{"metadatas":{}}`, "?token=wrong", 401},
		{`{"metadatas":{}}`, "", 400},
		{`{"metadatas":{}}`, "?token=" + token + "&token=" + token, 400},
		{`{"metadatas":[]}`, "?token=" + token, 400},
		{`{"metadatas":null}`, "?token=" + token, 400},
		{`{"metadatas":1}`, "?token=" + token, 400},
		{`{"metadatas":{"a":"` + strings.Repeat("x", maxMetadataBytes) + `"}}`, "?token=" + token, 400},
		{`{"metadatas":{}} {}`, "?token=" + token, 400},
	} {
		w := httptest.NewRecorder()
		handler.RegisterSession(w, httptest.NewRequest("POST", "/webhook/sessions"+tc.path, strings.NewReader(tc.body)))
		if w.Code != tc.status {
			t.Fatalf("register %s: %d %s", tc.path, w.Code, w.Body.String())
		}
		if w.Code == 201 {
			var item WebhookSession
			if json.Unmarshal(w.Body.Bytes(), &item) != nil || !validID(item.Session) || item.TokenKey != tokenHash(token) {
				t.Fatal("invalid session response")
			}
		}
	}
	inactive := strings.Repeat("c", 32)
	wInactive := httptest.NewRecorder()
	handler.Sessions(wInactive, httptest.NewRequest("POST", "/api/v1/webhook-sessions", strings.NewReader(`{"token":"`+inactive+`","metadatas":{}}`)))
	if wInactive.Code != 400 {
		t.Fatalf("invalid management token must not expire login: %d", wInactive.Code)
	}
	draft := strings.Repeat("b", 32)
	_, _ = service.StartCapture(draft, "GET")
	input := `{"token":"` + draft + `","metadatas":{"customer":"draft"}}`
	w := httptest.NewRecorder()
	handler.Sessions(w, httptest.NewRequest("POST", "/api/v1/webhook-sessions", strings.NewReader(input)))
	if w.Code != 201 {
		t.Fatalf("draft registration: %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	handler.RegisterSession(w, httptest.NewRequest("POST", "/webhook/sessions?token="+draft, strings.NewReader(`{"metadatas":{}}`)))
	if w.Code != 401 {
		t.Fatal("public registration must reject drafts")
	}
	w = httptest.NewRecorder()
	handler.Receive(w, httptest.NewRequest("GET", "/webhook?token="+draft+"&session="+sessionUUID+"&event=draft", nil))
	state, _ := service.CaptureState(draft)
	if w.Code != 200 || state.Sample == nil || state.Sample.Session != sessionUUID || strings.Contains(state.Sample.Body, "session") || string(state.Sample.Metadatas) != `{"customer":"draft"}` {
		t.Fatalf("draft capture failed: %d %+v", w.Code, state.Sample)
	}
}

func TestSessionKeyUsesStableStoredIdentity(t *testing.T) {
	token := strings.Repeat("a", 32)
	store := newMemorySessions(token)
	store.endpoint.TokenKey = tokenHash("stable legacy identity")
	service := NewService(store)
	before, err := service.sessionKey(context.Background(), token, false)
	if err != nil {
		t.Fatal(err)
	}
	store.endpoint.Token = tokenHash(token)
	after, err := service.sessionKey(context.Background(), token, false)
	if err != nil || before != after || after != store.endpoint.TokenKey {
		t.Fatal("legacy token recall changed session identity")
	}
}

func TestSessionRegistrationRequiresBoundToken(t *testing.T) {
	store := newMemorySessions(strings.Repeat("a", 32))
	handler := NewHandler(NewService(store))
	for _, body := range []string{`{"metadatas":{}}`, `{"token":"","metadatas":{}}`, `{"token":"   ","metadatas":{}}`, `{"token":"` + strings.Repeat("b", 32) + `","metadatas":{}}`} {
		w := httptest.NewRecorder()
		handler.Sessions(w, httptest.NewRequest("POST", "/api/v1/webhook-sessions", strings.NewReader(body)))
		if w.Code != 400 || len(store.sessions) != 0 {
			t.Fatalf("session created without valid bound token: %d %s", w.Code, w.Body.String())
		}
	}
}

func TestGlobalTemplatesDoNotAuthorizeCrossTokenSessions(t *testing.T) {
	tokenA, tokenB := strings.Repeat("a", 32), strings.Repeat("b", 32)
	store := newMemorySessions(tokenA)
	handler := NewHandler(NewService(store))
	w := httptest.NewRecorder()
	handler.SessionTemplates(w, httptest.NewRequest("POST", "/api/v1/session-templates", strings.NewReader(`{"name":"Shared metadata","metadatas":{"customer":"Example"}}`)))
	if w.Code != 201 || strings.Contains(w.Body.String(), "token_key") {
		t.Fatalf("template must be global: %d %s", w.Code, w.Body.String())
	}
	var template SessionTemplate
	if err := json.Unmarshal(w.Body.Bytes(), &template); err != nil {
		t.Fatal(err)
	}
	store.endpoint.MetadataTemplateID = template.ID
	store.endpoint.MetadataTemplate = &template
	w = httptest.NewRecorder()
	handler.RegisterSession(w, httptest.NewRequest("POST", "/webhook/sessions?token="+tokenA, strings.NewReader(`{"metadatas":{"customer":"Real customer"}}`)))
	if w.Code != 201 {
		t.Fatalf("register: %d %s", w.Code, w.Body.String())
	}
	// A different webhook choosing the same template still cannot use A's UUID.
	store.endpoint.Token = tokenB
	store.hash = tokenB
	w = httptest.NewRecorder()
	handler.Receive(w, httptest.NewRequest("GET", "/webhook?token="+tokenB+"&session="+sessionUUID, nil))
	if w.Code != 404 || store.sample.Session != "" {
		t.Fatalf("shared template allowed cross-token session: %d %s", w.Code, w.Body.String())
	}
	store.endpoint.Token = tokenA
	store.hash = tokenA
	store.endpoint.CaptureOnly = true
	w = httptest.NewRecorder()
	handler.Receive(w, httptest.NewRequest("GET", "/webhook?token="+tokenA+"&session="+sessionUUID, nil))
	if w.Code != 200 || store.sample.Session != sessionUUID || string(store.sample.Metadatas) != `{"customer":"Real customer"}` {
		t.Fatal("owner session must use registered values, not template defaults")
	}
}

func TestSessionMetadataRenderingAndPreview(t *testing.T) {
	metadata := json.RawMessage(`{"customer":"Acme","count":2,"ids":[1,2],"a/b":{"with space":true}}`)
	source := `{"customer":"{{metadatas.customer}}","count":"{{metadatas.count}}","ids":"{{metadatas.ids}}","pointer":"{{metadatas#/a~1b/with space}}","event":"{{body.event}}","absent":"{{metadatas.missing}}","text":"Hi {{metadatas.missing}}!"}`
	endpoint := Endpoint{BodyMode: "template", BodyTemplate: json.RawMessage(source)}
	if !validTemplate(map[string]any{"all": "{{metadatas}}", "pointer": "{{metadatas#/a~1b/with space}}"}) {
		t.Fatal("metadata references rejected")
	}
	raw, _, err := preparePayload(endpoint, []byte(`{"event":"alert"}`), "application/json", metadata)
	want := `{"absent":null,"count":2,"customer":"Acme","event":"alert","ids":[1,2],"pointer":true,"text":"Hi !"}`
	if err != nil || string(raw) != want {
		t.Fatalf("render: %s %v", raw, err)
	}
	service := NewService(newMemorySessions(strings.Repeat("a", 32)))
	preview, err := service.Preview(context.Background(), PreviewRequest{UpdateRequest: UpdateRequest{BodyMode: "template", BodyTemplate: json.RawMessage(source), DestinationURL: "https://example.com"}, SampleBody: `{"event":"alert"}`, Metadatas: metadata})
	if err != nil || preview.Body != want {
		t.Fatalf("preview mismatch: %+v %v", preview, err)
	}
	raw, _, err = preparePayload(endpoint, []byte(`{"event":"alert"}`), "application/json")
	var absent map[string]any
	_ = json.Unmarshal(raw, &absent)
	if err != nil || absent["customer"] != nil || absent["text"] != "Hi !" {
		t.Fatal("missing metadata defaults failed")
	}
	endpoint.BodyTemplate = json.RawMessage(`{"all":"{{metadatas}}"}`)
	raw, _, err = preparePayload(endpoint, []byte("raw input"), "text/plain")
	if err != nil || string(raw) != `{"all":{}}` {
		t.Fatalf("metadata-only raw body: %s %v", raw, err)
	}
	endpoint.BodyTemplate = json.RawMessage(`{"event":"{{body.missing}}"}`)
	if _, _, err = preparePayload(endpoint, []byte(`{}`), "application/json"); err != ErrPayload {
		t.Fatal("missing body field must still fail")
	}
	endpoint.BodyMode = "original"
	raw, content, err := preparePayload(endpoint, []byte("raw input"), "text/plain", metadata)
	if err != nil || string(raw) != "raw input" || content != "text/plain" {
		t.Fatal("original body changed")
	}
}

func TestReceiveSessionOwnershipDeletionAndSampleReset(t *testing.T) {
	token := strings.Repeat("a", 32)
	store := newMemorySessions(token)
	deliveries := []string{}
	var deliveryMu sync.Mutex
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var data map[string]any
		_ = json.NewDecoder(r.Body).Decode(&data)
		raw, _ := json.Marshal(data)
		deliveryMu.Lock()
		deliveries = append(deliveries, string(raw))
		deliveryMu.Unlock()
		w.WriteHeader(200)
	}))
	defer target.Close()
	store.endpoint.DestinationURL = target.URL
	store.endpoint.BodyMode = "template"
	store.endpoint.BodyTemplate = json.RawMessage(`{"customer":"{{metadatas.customer}}","body":"{{body}}"}`)
	store.sessions[sessionUUID] = WebhookSession{Session: sessionUUID, TokenKey: tokenHash(token), Metadatas: json.RawMessage(`{"customer":"Acme"}`)}
	handler := NewHandler(NewService(store))
	call := func(method, query, body string, status int) {
		t.Helper()
		w := httptest.NewRecorder()
		handler.Receive(w, httptest.NewRequest(method, "/webhook?token="+token+query, strings.NewReader(body)))
		deliveryMu.Lock()
		deliveryMu.Unlock()
		if w.Code != status {
			t.Fatalf("%s %s: %d %s", method, query, w.Code, w.Body.String())
		}
	}
	call("GET", "&session="+sessionUUID+"&event=test", "", 200)
	if deliveries[0] != `{"body":{"event":"test"},"customer":"Acme"}` || store.sample.Session != sessionUUID {
		t.Fatalf("wrong delivery/sample: %v %+v", deliveries, store.sample)
	}
	call("POST", "&session="+sessionUUID, `{"session":"body field"}`, 200)
	call("GET", "&session=invalid", "", 400)
	call("GET", "&session=", "", 400)
	call("GET", "&session="+sessionUUID+"&session="+sessionUUID, "", 400)
	item := store.sessions[sessionUUID]
	item.TokenKey = tokenHash("other token")
	store.sessions[sessionUUID] = item
	call("GET", "&session="+sessionUUID, "", 404)
	_ = store.DeleteSession(context.Background(), sessionUUID)
	call("GET", "&session="+sessionUUID, "", 404)
	if len(deliveries) != 2 {
		t.Fatal("invalid session forwarded")
	}
	call("GET", "&event=plain", "", 200)
	if store.sample.Session != "" || len(store.sample.Metadatas) != 0 || deliveries[2] != `{"body":{"event":"plain"},"customer":null}` {
		t.Fatalf("session context leaked: %+v %v", store.sample, deliveries)
	}
}
