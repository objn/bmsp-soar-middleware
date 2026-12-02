package webhook

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSaveRequiresDestination(t *testing.T) {
	store := &testStore{}
	if _, err := NewService(store).Create(context.Background(), CreateRequest{Name: "Route"}); err != ErrInvalid {
		t.Fatal("missing destination was accepted")
	}
	if _, err := NewService(store).Create(context.Background(), CreateRequest{Name: "Route", DestinationURL: "https://example.com/events"}); err != nil {
		t.Fatal(err)
	}
	if len(store.created.Token) != 32 || store.created.CaptureOnly {
		t.Fatal("saved route must have a token and forward normally")
	}
}

func TestCaptureSavesBodyWithoutForwarding(t *testing.T) {
	token := strings.Repeat("a", 32)
	store := &testStore{endpoint: Endpoint{ID: "9bc2624a-893a-4241-868a-b3500a81de4b", CaptureOnly: true, DestinationURL: "http://127.0.0.1:1/should-not-send"}, hash: tokenHash(token)}
	r := httptest.NewRequest("POST", "/webhook?token="+token, strings.NewReader(`{"Incident ID":"42"}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	NewHandler(NewService(store)).Receive(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"status":"captured"`) || store.sample.Body != `{"Incident ID":"42"}` {
		t.Fatalf("capture failed: %d %s", w.Code, w.Body.String())
	}
}

func TestMappingPreviewWithSpacedFieldsAndPointers(t *testing.T) {
	input := PreviewRequest{UpdateRequest: UpdateRequest{BodyMode: "template", DestinationMethod: "POST", DestinationURL: "http://127.0.0.1:1/no-network", BodyTemplate: json.RawMessage(`{"id":"{{body#/data/0/Incident ID}}","slash":"{{body#/a~1b/~0key}}","all":"{{body#}}"}`)}, SampleBody: `{"data":[{"Incident ID":"42"}],"a/b":{"~key":5}}`, ContentType: "application/json"}
	preview, err := NewService(&testStore{}).Preview(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]any
	if json.Unmarshal([]byte(preview.Body), &result) != nil || result["id"] != "42" || result["slash"] != float64(5) || preview.Status != "ready" {
		t.Fatalf("unexpected preview %+v", preview)
	}
}

func TestDraftCaptureBeforeSavingRoute(t *testing.T) {
	service := NewService(&testStore{err: ErrToken})
	token := strings.Repeat("b", 32)
	if _, err := service.StartCapture(token); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "/webhook?token="+token, strings.NewReader(`{"value":42}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	NewHandler(service).Receive(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"status":"captured"`) {
		t.Fatalf("draft capture failed: %d %s", w.Code, w.Body.String())
	}
	state, err := service.CaptureState(token)
	if err != nil || state.Listening || state.Sample == nil || state.Sample.Body != `{"value":42}` {
		t.Fatal("captured sample not available")
	}
	if captured, _ := service.captureInput(token, "POST", "application/json", []byte(`{}`)); captured {
		t.Fatal("capture should only intercept one request")
	}
	service.StopCapture(token)
	if _, err := service.CaptureState(token); err != ErrNoSample {
		t.Fatal("capture did not stop")
	}
}

func TestCaptureWaitsForSelectedMethod(t *testing.T) {
	service := NewService(&testStore{})
	token := strings.Repeat("c", 32)
	if _, err := service.StartCapture(token, "GET"); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	NewHandler(service).Receive(w, httptest.NewRequest("POST", "/webhook?token="+token, strings.NewReader(`{}`)))
	if w.Code != 405 {
		t.Fatalf("wrong method should return 405, got %d", w.Code)
	}
	if captured, err := service.captureInput(token, "POST", "application/json", []byte(`{}`)); captured || err != ErrCaptureMethod {
		t.Fatal("wrong method was captured")
	}
	state, _ := service.CaptureState(token)
	if !state.Listening {
		t.Fatal("wrong method stopped the listener")
	}
	if captured, err := service.captureInput(token, "GET", "application/json", []byte(`{"event":"test"}`)); !captured || err != nil {
		t.Fatal("selected method was not captured")
	}
}
