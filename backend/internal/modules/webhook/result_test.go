package webhook

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"bmsp-soar-middleware/internal/platform/database"
	"github.com/go-chi/chi/v5"
)

func TestResultPersistenceAndExpiry(t *testing.T) {
	raw := os.Getenv("DATABASE_TEST_URL")
	if raw == "" {
		t.Skip("set DATABASE_TEST_URL for receipt persistence integration test")
	}
	root, err := database.Open(raw)
	if err != nil {
		t.Fatal(err)
	}
	schema := "bmsp_result_test_" + strings.ToLower(rand.Text())
	if _, err = root.Exec(`CREATE SCHEMA ` + schema); err != nil {
		root.Close()
		t.Fatal(err)
	}
	parsed, _ := url.Parse(raw)
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	db, err := database.Open(parsed.String())
	if err != nil {
		root.Exec(`DROP SCHEMA ` + schema + ` CASCADE`)
		root.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close(); root.Exec(`DROP SCHEMA ` + schema + ` CASCADE`); root.Close() })
	ctx := context.Background()
	if err = database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	sends := 0
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { sends++; w.WriteHeader(202) }))
	defer target.Close()
	service := NewService(NewRepository(db))
	endpoint, err := service.Create(ctx, CreateRequest{Name: "Receipt test", DestinationURL: target.URL})
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(service)
	r := httptest.NewRequest("GET", "/webhook?token="+endpoint.Token+"&customer=CAAT&request_id=REQ-001&ip=10.0.0.1&ip=10.0.0.2", nil)
	r.Header.Set("Accept", "text/html")
	w := httptest.NewRecorder()
	h.Receive(w, r)
	if w.Code != 303 || sends != 1 {
		t.Fatalf("delivery failed: %d %s", w.Code, w.Body.String())
	}
	id := strings.TrimPrefix(w.Header().Get("Location"), "webhook/results/")
	if !validID(id) {
		t.Fatal("receipt id is not UUID")
	}
	if err = database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	fresh := NewRepository(db)
	result, err := fresh.GetResult(ctx, id)
	if err != nil || result.Status != "forwarded" || result.Details.Customer != "CAAT" || len(result.Details.IPs) != 2 {
		t.Fatalf("receipt did not survive reinitialization: %+v %v", result, err)
	}
	if ttl := result.ExpiresAt.Sub(result.CreatedAt); ttl != 24*time.Hour {
		t.Fatalf("unexpected receipt TTL: %v", ttl)
	}
	var details string
	if err = db.QueryRow(`SELECT details::text FROM bmsp_middleware_webhook_results WHERE id=$1`, id).Scan(&details); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(details, endpoint.Token) || strings.Contains(details, target.URL) {
		t.Fatal("receipt stored private configuration")
	}
	var count int
	if err = db.QueryRow(`SELECT count(*) FROM bmsp_middleware_webhook_endpoints WHERE id=$1`, endpoint.ID).Scan(&count); err != nil || count != 1 {
		t.Fatal("initialization changed existing webhook")
	}
	if _, err = db.Exec(`UPDATE bmsp_middleware_webhook_results SET expires_at=NOW()-INTERVAL '1 second' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	if _, err = fresh.GetResult(ctx, id); !errors.Is(err, errResultNotFound) {
		t.Fatalf("expired receipt is still accessible: %v", err)
	}
	if _, err = fresh.BeginResult(ctx); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(`SELECT count(*) FROM bmsp_middleware_webhook_results WHERE id=$1`, id).Scan(&count); err != nil || count != 0 {
		t.Fatal("expired receipt not cleaned up")
	}
	if sends != 1 {
		t.Fatal("reading results redelivered webhook")
	}
}

func TestAcceptPreference(t *testing.T) {
	for _, tc := range []struct {
		accept string
		html   bool
	}{
		{"", false}, {"*/*", false}, {"application/json", false},
		{"text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8", true},
		{"text/html", true}, {"text/*", true}, {"text/html,application/json", false},
		{"text/html;q=0.5,application/json", false}, {"text/html,application/json;q=0.5", true},
		{"text/html;q=0,*/*;q=1", false}, {"text/html;q=0,text/*;q=1", false},
		{"text/html;q=NaN", false}, {"text/html;q=2", false}, {"text/html;q=invalid", false},
	} {
		t.Run(tc.accept, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/webhook", nil)
			r.Header.Set("Accept", tc.accept)
			if got := prefersHTML(r); got != tc.html {
				t.Fatalf("HTML=%v, want %v", got, tc.html)
			}
		})
	}
}

func TestBrowserCaptureBeforeSavingAndBodyLimit(t *testing.T) {
	token := strings.Repeat("a", 32)
	s := &receiptStore{}
	service := NewService(s)
	if _, err := service.StartCapture(token, "POST"); err != nil {
		t.Fatal(err)
	}
	h := NewHandler(service)
	r := httptest.NewRequest("POST", "/webhook?token="+token, strings.NewReader(strings.Repeat("x", maxBodyBytes+1)))
	r.Header.Set("Accept", "text/html")
	w := httptest.NewRecorder()
	h.Receive(w, r)
	if w.Code != 413 || s.begins != 0 {
		t.Fatal("oversized body was processed")
	}
	r = httptest.NewRequest("GET", "/webhook?token="+token, nil)
	r.Header.Set("Accept", "text/html")
	w = httptest.NewRecorder()
	h.Receive(w, r)
	state, _ := service.CaptureState(token)
	if w.Code != 303 || s.result.HTTPStatus != 405 || !state.Listening {
		t.Fatal("wrong method consumed receive test")
	}
	r = httptest.NewRequest("POST", "/webhook?token="+token, strings.NewReader(`{"customer":"CAAT"}`))
	r.Header.Set("Accept", "text/html")
	r.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	h.Receive(w, r)
	state, _ = service.CaptureState(token)
	if w.Code != 303 || s.result.Status != "captured" || state.Listening || state.Sample == nil || state.Sample.Body != `{"customer":"CAAT"}` {
		t.Fatalf("unsaved capture failed: %d %+v %+v", w.Code, s.result, state)
	}
}

const receiptID = "72aa728c-67cd-4ee0-9361-9b22f452643e"

type receiptStore struct {
	testStore
	result              publicResult
	beginErr, finishErr error
	begins              int
}

func (s *receiptStore) BeginResult(context.Context) (publicResult, error) {
	s.begins++
	s.result = publicResult{ID: receiptID, Status: "pending", CreatedAt: time.Now()}
	return s.result, s.beginErr
}
func (s *receiptStore) FinishResult(_ context.Context, _ string, status string, code int, details resultDetails) error {
	if s.finishErr != nil {
		return s.finishErr
	}
	s.result.Status = status
	s.result.HTTPStatus = code
	s.result.Details = details
	return nil
}
func (s *receiptStore) GetResult(_ context.Context, id string) (publicResult, error) {
	if id != s.result.ID {
		return publicResult{}, errResultNotFound
	}
	return s.result, nil
}

func receiptRouter(s *receiptStore) http.Handler {
	h := NewHandler(NewService(s))
	r := chi.NewRouter()
	r.Get("/webhook", h.Receive)
	r.Post("/webhook", h.Receive)
	r.Get("/webhook/results/{id}", h.Result)
	return r
}

func TestBrowserReceiptDoesNotRedeliver(t *testing.T) {
	for _, method := range []string{"GET", "POST"} {
		t.Run(method, func(t *testing.T) {
			deliveries := 0
			var delivered string
			target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				deliveries++
				body, _ := io.ReadAll(r.Body)
				delivered = string(body)
				w.WriteHeader(202)
			}))
			defer target.Close()
			token := strings.Repeat("a", 32)
			s := &receiptStore{testStore: testStore{endpoint: Endpoint{DestinationURL: target.URL}, hash: token}}
			router := receiptRouter(s)
			path := "/webhook?token=" + token
			body := `{"customer":"CAAT","request_id":"REQ-MOCK-001","decision":"approve","ip":["192.168.3.100","10.0.100.2","171.111.128.8"]}`
			if method == "GET" {
				path += "&customer=CAAT&request_id=REQ-MOCK-001&decision=approve&ip=192.168.3.100&ip=10.0.100.2&ip=171.111.128.8"
				body = ""
			}
			r := httptest.NewRequest(method, path, strings.NewReader(body))
			r.Header.Set("Accept", "text/html,application/xhtml+xml,*/*;q=0.8")
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)
			if w.Code != 303 || w.Header().Get("Location") != "webhook/results/"+receiptID {
				t.Fatalf("unexpected redirect: %d %v %s", w.Code, w.Header(), w.Body.String())
			}
			base, _ := url.Parse("https://soc.bmsp.tech/mid/api/webhook?token=" + token)
			relative, _ := url.Parse(w.Header().Get("Location"))
			if got := base.ResolveReference(relative).String(); got != "https://soc.bmsp.tech/mid/api/webhook/results/"+receiptID {
				t.Fatal("proxy prefix lost: " + got)
			}
			if !strings.Contains(delivered, `"ip":["192.168.3.100","10.0.100.2","171.111.128.8"]`) || strings.Contains(delivered, token) {
				t.Fatal("payload changed or token forwarded: " + delivered)
			}
			for i := 0; i < 3; i++ {
				page := httptest.NewRecorder()
				router.ServeHTTP(page, httptest.NewRequest("GET", "/webhook/results/"+receiptID, nil))
				if page.Code != 200 {
					t.Fatalf("result failed: %d %s", page.Code, page.Body.String())
				}
				for _, want := range []string{"ส่งข้อมูลเรียบร้อยแล้ว", "CAAT", "REQ-MOCK-001", "approve", "192.168.3.100", "10.0.100.2", "171.111.128.8"} {
					if !strings.Contains(page.Body.String(), want) {
						t.Fatal("missing receipt detail: " + want)
					}
				}
				if strings.Contains(page.Body.String(), token) || strings.Contains(page.Body.String(), target.URL) {
					t.Fatal("receipt leaked token or destination")
				}
				if page.Header().Get("Referrer-Policy") != "no-referrer" || page.Header().Get("Cache-Control") != "no-store" || !strings.Contains(page.Header().Get("Content-Security-Policy"), "script-src 'nonce-") {
					t.Fatal("missing receipt security headers")
				}
			}
			if deliveries != 1 || s.begins != 1 {
				t.Fatalf("redelivered: deliveries=%d receipts=%d", deliveries, s.begins)
			}
		})
	}
}

func TestJSONDoesNotCreateReceipt(t *testing.T) {
	token := strings.Repeat("a", 32)
	for _, accept := range []string{"", "*/*", "application/json", "text/html,application/json"} {
		s := &receiptStore{testStore: testStore{endpoint: Endpoint{CaptureOnly: true}, hash: token}}
		r := httptest.NewRequest("GET", "/webhook?token="+token, nil)
		r.Header.Set("Accept", accept)
		w := httptest.NewRecorder()
		receiptRouter(s).ServeHTTP(w, r)
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"status":"captured"`) || s.begins != 0 || w.Header().Get("Location") != "" {
			t.Fatalf("API behavior changed for %q: %d %s", accept, w.Code, w.Body.String())
		}
	}
}

func TestBrowserReceiptStates(t *testing.T) {
	for _, tc := range []struct {
		name                                 string
		capture, skip, failBegin, failFinish bool
		targetStatus                         int
		state, title                         string
	}{
		{name: "captured", capture: true, state: "captured", title: "ได้รับข้อมูลทดสอบแล้ว"},
		{name: "skipped", skip: true, state: "skipped", title: "รับข้อมูลแล้ว แต่ไม่ได้ส่งต่อ"},
		{name: "destination failure", targetStatus: 500, state: "failed", title: "ไม่สามารถส่งข้อมูลได้"},
		{name: "storage unavailable before sending", failBegin: true},
		{name: "storage unavailable after sending", failFinish: true, state: "pending", title: "กำลังตรวจสอบผลลัพธ์"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sends := 0
			target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				sends++
				code := tc.targetStatus
				if code == 0 {
					code = 202
				}
				w.WriteHeader(code)
			}))
			defer target.Close()
			token := strings.Repeat("a", 32)
			s := &receiptStore{testStore: testStore{hash: token, endpoint: Endpoint{DestinationURL: target.URL, CaptureOnly: tc.capture}}}
			if tc.skip {
				s.endpoint.Conditions = []Condition{{Field: "body.customer", Equals: []byte(`"other"`)}}
			}
			if tc.failBegin {
				s.beginErr = errors.New("database unavailable")
			}
			if tc.failFinish {
				s.finishErr = errors.New("database unavailable")
			}
			router := receiptRouter(s)
			r := httptest.NewRequest("GET", "/webhook?token="+token+"&customer=CAAT", nil)
			r.Header.Set("Accept", "text/html")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)
			if tc.failBegin {
				if w.Code != 503 || sends != 0 {
					t.Fatal("request sent without receipt storage")
				}
				return
			}
			if w.Code != 303 || s.result.Status != tc.state {
				t.Fatalf("wrong state: %d %+v", w.Code, s.result)
			}
			page := httptest.NewRecorder()
			router.ServeHTTP(page, httptest.NewRequest("GET", "/webhook/results/"+receiptID, nil))
			if !strings.Contains(page.Body.String(), tc.title) {
				t.Fatal("wrong result page: " + page.Body.String())
			}
			want := 1
			if tc.skip || tc.capture {
				want = 0
			}
			if sends != want {
				t.Fatalf("sends=%d want %d", sends, want)
			}
		})
	}
}

func TestBrowserInvalidRequestsAndEscaping(t *testing.T) {
	token := strings.Repeat("a", 32)
	s := &receiptStore{testStore: testStore{hash: token, endpoint: Endpoint{CaptureOnly: true}}}
	router := receiptRouter(s)
	for _, path := range []string{"/webhook", "/webhook?token=wrong", "/webhook?token=" + strings.Repeat("b", 32), "/webhook?token=" + token + "&token=" + token} {
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("Accept", "text/html")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != 401 || s.begins != 0 {
			t.Fatalf("invalid request allocated receipt: %d", w.Code)
		}
	}
	r := httptest.NewRequest("GET", "/webhook?token="+token+"&customer="+url.QueryEscape(`<script>alert('x')</script>`), nil)
	r.Header.Set("Accept", "text/html")
	router.ServeHTTP(httptest.NewRecorder(), r)
	page := httptest.NewRecorder()
	router.ServeHTTP(page, httptest.NewRequest("GET", "/webhook/results/"+receiptID, nil))
	if strings.Contains(page.Body.String(), "<script>alert(") || !strings.Contains(page.Body.String(), "&lt;script&gt;") {
		t.Fatal("unescaped customer data")
	}
	for _, id := range []string{"invalid", "72aa728c-67cd-4ee0-9361-9b22f452643f"} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", "/webhook/results/"+id, nil))
		if w.Code != 404 {
			t.Fatal("unknown result did not return 404")
		}
	}
}
