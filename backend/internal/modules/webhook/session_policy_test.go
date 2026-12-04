package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSessionPolicyValidation(t *testing.T) {
	now := time.Now()
	future, past := now.Add(time.Hour), now.Add(-time.Hour)
	one, zero, tooMany := int64(1), int64(0), int64(1000000001)
	for _, tc := range []struct {
		policy SessionPolicy
		valid  bool
	}{
		{SessionPolicy{}, true}, {SessionPolicy{ExpirationMode: "unlimited"}, true}, {SessionPolicy{ExpirationMode: "single_use"}, true},
		{SessionPolicy{ExpirationMode: "expires_at", ExpiresAt: &future}, true}, {SessionPolicy{ExpirationMode: "max_uses", MaxUses: &one}, true},
		{SessionPolicy{ExpirationMode: "unknown"}, false}, {SessionPolicy{ExpirationMode: "expires_at"}, false},
		{SessionPolicy{ExpirationMode: "expires_at", ExpiresAt: &past}, false}, {SessionPolicy{ExpirationMode: "expires_at", ExpiresAt: &now}, false},
		{SessionPolicy{ExpirationMode: "max_uses"}, false}, {SessionPolicy{ExpirationMode: "max_uses", MaxUses: &zero}, false},
		{SessionPolicy{ExpirationMode: "max_uses", MaxUses: &tooMany}, false}, {SessionPolicy{ExpirationMode: "unlimited", MaxUses: &one}, false},
		{SessionPolicy{ExpirationMode: "single_use", ExpiresAt: &future}, false}, {SessionPolicy{ExpirationMode: "expires_at", ExpiresAt: &future, MaxUses: &one}, false},
	} {
		if _, err := normalizeSessionPolicy(tc.policy, now); (err == nil) != tc.valid {
			t.Fatalf("policy %+v: %v", tc.policy, err)
		}
	}
	normalized, err := normalizeSessionPolicy(SessionPolicy{ExpirationMode: "single_use"}, now)
	if err != nil || normalized.MaxUses == nil || *normalized.MaxUses != 1 {
		t.Fatal("single-use must normalize to one use")
	}
}

func TestSessionPolicyRegistrationAndReadOnlyChecks(t *testing.T) {
	token := strings.Repeat("a", 32)
	store := newMemorySessions(token)
	service := NewService(store)
	handler := NewHandler(service)
	future := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	for _, tc := range []struct {
		fields string
		status int
		mode   string
	}{
		{``, 201, "unlimited"}, {`,"expiration_mode":"single_use"`, 201, "single_use"},
		{`,"expiration_mode":"max_uses","max_uses":3`, 201, "max_uses"},
		{`,"expiration_mode":"expires_at","expires_at":"` + future + `"`, 201, "expires_at"},
		{`,"expiration_mode":"max_uses","max_uses":0`, 400, ""},
		{`,"expiration_mode":"max_uses","max_uses":1.5`, 400, ""},
		{`,"expiration_mode":"expires_at","expires_at":"2000-01-01T00:00:00Z"`, 400, ""},
		{`,"expiration_mode":"unknown"`, 400, ""},
	} {
		w := httptest.NewRecorder()
		handler.RegisterSession(w, httptest.NewRequest("POST", "/webhook/sessions?token="+token, strings.NewReader(`{"metadatas":{}`+tc.fields+`}`)))
		if w.Code != tc.status {
			t.Fatalf("%s: %d %s", tc.fields, w.Code, w.Body.String())
		}
		if tc.status == 201 {
			var item WebhookSession
			if err := json.Unmarshal(w.Body.Bytes(), &item); err != nil {
				t.Fatal(err)
			}
			if item.ExpirationMode != tc.mode || item.UseCount != 0 || item.Status != "active" {
				t.Fatalf("bad registration: %+v", item)
			}
			for i := 0; i < 3; i++ {
				if _, err := service.resolveSession(context.Background(), token, item.Session); err != nil {
					t.Fatal(err)
				}
			}
			if store.sessions[item.Session].UseCount != 0 {
				t.Fatal("read-only checks consumed session")
			}
		}
	}
}

func TestSessionUsageLimitsAreAtomic(t *testing.T) {
	for _, limit := range []int64{1, 7} {
		store := newMemorySessions(strings.Repeat("a", 32))
		mode := "max_uses"
		if limit == 1 {
			mode = "single_use"
		}
		policy, _ := normalizeSessionPolicy(SessionPolicy{ExpirationMode: mode, MaxUses: &limit}, time.Now())
		item, err := store.CreateSession(context.Background(), tokenHash(store.endpoint.Token), json.RawMessage(`{}`), policy)
		if err != nil {
			t.Fatal(err)
		}
		var admitted atomic.Int64
		var wait sync.WaitGroup
		for i := 0; i < 40; i++ {
			wait.Add(1)
			go func() {
				defer wait.Done()
				reserved, err := store.ReserveSession(context.Background(), item.TokenKey, item.Session)
				if err == nil {
					err = store.FinishSession(context.Background(), reserved.ReservationID, true)
				}
				if err == nil {
					admitted.Add(1)
				} else if !errors.Is(err, ErrSessionInactive) && !errors.Is(err, ErrSessionBusy) {
					t.Errorf("unexpected consume error: %v", err)
				}
			}()
		}
		wait.Wait()
		if admitted.Load() != limit {
			t.Fatalf("admitted %d requests for limit %d", admitted.Load(), limit)
		}
	}
}

func TestReceiveExpiredAndSingleUseSessions(t *testing.T) {
	token := strings.Repeat("a", 32)
	store := newMemorySessions(token)
	store.endpoint.CaptureOnly = true
	service := NewService(store)
	handler := NewHandler(service)
	policy, _ := normalizeSessionPolicy(SessionPolicy{ExpirationMode: "single_use"}, time.Now())
	item, _ := store.CreateSession(context.Background(), tokenHash(token), json.RawMessage(`{}`), policy)
	call := func(method, body string) int {
		w := httptest.NewRecorder()
		handler.Receive(w, httptest.NewRequest(method, "/webhook?token="+token+"&session="+item.Session, strings.NewReader(body)))
		return w.Code
	}
	if status := call("POST", strings.Repeat("x", maxBodyBytes+1)); status != 413 {
		t.Fatalf("oversize: %d", status)
	}
	if store.sessions[item.Session].UseCount != 0 {
		t.Fatal("oversize body consumed session")
	}
	_, _ = service.StartCapture(token, "POST")
	if status := call("GET", ""); status != 405 {
		t.Fatalf("capture method mismatch: %d", status)
	}
	if store.sessions[item.Session].UseCount != 0 {
		t.Fatal("wrong capture method consumed session")
	}
	service.StopCapture(token)
	if status := call("GET", ""); status != 200 || store.sessions[item.Session].UseCount != 0 {
		t.Fatal("capture-only request consumed session")
	}
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(202) }))
	defer target.Close()
	store.endpoint.CaptureOnly = false
	store.endpoint.DestinationURL = target.URL
	if status := call("GET", ""); status != 200 {
		t.Fatalf("first use: %d", status)
	}
	if status := call("GET", ""); status != 410 {
		t.Fatalf("reuse: %d", status)
	}
	expired := time.Now().Add(-time.Second)
	item.ExpiresAt = &expired
	item.MaxUses = nil
	item.ExpirationMode = "expires_at"
	item.UseCount = 0
	store.sessions[item.Session] = item
	if status := call("GET", ""); status != 410 {
		t.Fatalf("expired: %d", status)
	}
	if store.sessions[item.Session].UseCount != 0 {
		t.Fatal("expired session was consumed")
	}
}

func TestFailedForwardDoesNotConsumeLimitedSession(t *testing.T) {
	token := strings.Repeat("a", 32)
	store := newMemorySessions(token)
	var deliveries atomic.Int64
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { deliveries.Add(1); w.WriteHeader(500) }))
	defer target.Close()
	store.endpoint.DestinationURL = target.URL
	policy, _ := normalizeSessionPolicy(SessionPolicy{ExpirationMode: "single_use"}, time.Now())
	item, _ := store.CreateSession(context.Background(), tokenHash(token), json.RawMessage(`{}`), policy)
	handler := NewHandler(NewService(store))
	for _, expected := range []int{502, 502} {
		w := httptest.NewRecorder()
		handler.Receive(w, httptest.NewRequest("GET", "/webhook?token="+token+"&session="+item.Session, nil))
		if w.Code != expected {
			t.Fatalf("expected %d got %d", expected, w.Code)
		}
	}
	if deliveries.Load() != 2 || store.sessions[item.Session].UseCount != 0 {
		t.Fatal("failed forwarding consumed session")
	}
}

func TestReservationsReleaseFailuresAndFinalizeOnce(t *testing.T) {
	store := newMemorySessions(strings.Repeat("a", 32))
	key := tokenHash(store.endpoint.Token)
	policy, _ := normalizeSessionPolicy(SessionPolicy{ExpirationMode: "single_use"}, time.Now())
	item, _ := store.CreateSession(context.Background(), key, json.RawMessage(`{}`), policy)
	reserved, err := store.ReserveSession(context.Background(), key, item.Session)
	if err != nil {
		t.Fatal(err)
	}
	if store.sessions[item.Session].UseCount != 0 {
		t.Fatal("reservation counted as successful use")
	}
	if _, err = store.ReserveSession(context.Background(), key, item.Session); !errors.Is(err, ErrSessionBusy) {
		t.Fatalf("pending reservation not protected: %v", err)
	}
	if err = store.FinishSession(context.Background(), reserved.ReservationID, false); err != nil {
		t.Fatal(err)
	}
	retried, err := store.ReserveSession(context.Background(), key, item.Session)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err = store.FinishSession(context.Background(), retried.ReservationID, true); err != nil {
			t.Fatal(err)
		}
	}
	if store.sessions[item.Session].UseCount != 1 {
		t.Fatal("finalization was not idempotent")
	}
}

func TestSkippedRequestDoesNotConsumeLimitedSession(t *testing.T) {
	token := strings.Repeat("a", 32)
	store := newMemorySessions(token)
	store.endpoint.DestinationURL = "https://example.com"
	store.endpoint.Conditions = []Condition{{Field: "event", Equals: json.RawMessage(`"allowed"`)}}
	policy, _ := normalizeSessionPolicy(SessionPolicy{ExpirationMode: "single_use"}, time.Now())
	item, _ := store.CreateSession(context.Background(), tokenHash(token), json.RawMessage(`{}`), policy)
	handler := NewHandler(NewService(store))
	for i := 0; i < 2; i++ {
		if i == 1 {
			store.endpoint.Rules = legacyRuleSet(store.endpoint.Conditions)
			store.endpoint.Conditions = nil
		}
		w := httptest.NewRecorder()
		handler.Receive(w, httptest.NewRequest("GET", "/webhook?token="+token+"&session="+item.Session+"&event=skip", nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"skipped"`) {
			t.Fatalf("skip failed: %d %s", w.Code, w.Body.String())
		}
	}
	if store.sessions[item.Session].UseCount != 0 || len(store.reservations) != 0 {
		t.Fatal("skipped requests consumed or retained reservation")
	}
}
