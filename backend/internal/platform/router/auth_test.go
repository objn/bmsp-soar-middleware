package router

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"

	"bmsp-soar-middleware/internal/modules/auth"
	"bmsp-soar-middleware/internal/modules/webhook"
	"bmsp-soar-middleware/internal/platform/database"
)

func authFixture(t *testing.T) (*sql.DB, http.Handler) {
	t.Helper()
	raw := os.Getenv("DATABASE_TEST_URL")
	if raw == "" {
		t.Skip("set DATABASE_TEST_URL for auth/RBAC integration tests")
	}
	root, err := database.Open(raw)
	if err != nil {
		t.Fatal(err)
	}
	random := make([]byte, 12)
	if _, err = rand.Read(random); err != nil {
		t.Fatal(err)
	}
	schema := "bmsp_auth_test_" + hex.EncodeToString(random)
	if _, err = root.Exec(`CREATE SCHEMA ` + schema); err != nil {
		t.Fatal(err)
	}
	parsed, _ := url.Parse(raw)
	q := parsed.Query()
	q.Set("search_path", schema)
	parsed.RawQuery = q.Encode()
	db, err := database.Open(parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close(); root.Exec(`DROP SCHEMA ` + schema + ` CASCADE`); root.Close() })
	if err = database.Migrate(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	return db, New(webhook.NewHandler(webhook.NewService(webhook.NewRepository(db))), auth.New(db, "http://localhost:3444", true, "test-register-secret-0123456789abcdef"))
}
func accountRequest(handler http.Handler, method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-CSRF-Protection", "1")
	r.Header.Set("Origin", "http://localhost:3444")
	if cookie != nil {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}
func status(t *testing.T, w *httptest.ResponseRecorder, expected int) {
	t.Helper()
	if w.Code != expected {
		t.Fatalf("got %d expected %d: %s", w.Code, expected, w.Body.String())
	}
}
func payload(t *testing.T, value any) string {
	t.Helper()
	b, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
func resultUser(t *testing.T, w *httptest.ResponseRecorder) auth.User {
	t.Helper()
	var u auth.User
	if err := json.Unmarshal(w.Body.Bytes(), &u); err != nil {
		t.Fatal(err)
	}
	return u
}

func TestAuthenticationAndRBAC(t *testing.T) {
	db, handler := authFixture(t)
	request := func(method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
		return accountRequest(handler, method, path, body, cookie)
	}
	status(t, request("GET", "/api/v1/webhook-endpoints", "", nil), 401)
	for _, path := range []string{"/api/v1/session-templates", "/api/v1/webhook-sessions"} {
		status(t, request("GET", path, "", nil), 401)
		status(t, request("POST", path, "{}", nil), 401)
	}
	status(t, request("POST", "/api/v1/users", `{}`, nil), 401)
	w := request("GET", "/api/v1/auth/status", "", nil)
	status(t, w, 200)
	if !strings.Contains(w.Body.String(), `"setup_required":true`) {
		t.Fatal("missing initial setup")
	}
	w = request("POST", "/api/v1/auth/setup", `{"email":"admin@example.com","name":"Admin","password":"test-password-123"}`, nil)
	status(t, w, 403)
	status(t, request("POST", "/api/v1/auth/setup/verify", `{"secret":"wrong"}`, nil), 403)
	w = request("POST", "/api/v1/auth/setup/verify", `{"secret":"test-register-secret-0123456789abcdef"}`, nil)
	status(t, w, 200)
	proof := w.Result().Cookies()[0]
	if !proof.HttpOnly || !proof.Secure || proof.MaxAge != 300 {
		t.Fatal("register proof cookie attributes incorrect")
	}
	w = request("GET", "/api/v1/auth/status", "", proof)
	status(t, w, 200)
	if !strings.Contains(w.Body.String(), `"setup_authorized":true`) {
		t.Fatal("verified secret did not unlock registration")
	}
	w = request("POST", "/api/v1/auth/setup", `{"email":"admin@example.com","name":"Admin","password":"test-password-123"}`, proof)
	status(t, w, 201)
	admin := resultUser(t, w)
	cookie := w.Result().Cookies()[0]
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode || cookie.MaxAge != 604800 {
		t.Fatal("session cookie attributes are incorrect")
	}
	status(t, request("POST", "/api/v1/auth/setup", `{"email":"other@example.com","name":"Other","password":"test-password-123"}`, proof), 409)
	w = request("GET", "/api/v1/auth/status", "", nil)
	if strings.Contains(w.Body.String(), `"setup_required":true`) {
		t.Fatal("setup remains open")
	}
	// A session cookie restores login without credentials. No password hash is exposed.
	w = request("GET", "/api/v1/auth/me", "", cookie)
	status(t, w, 200)
	if strings.Contains(w.Body.String(), "password") {
		t.Fatal("password data exposed")
	}
	users := map[string]auth.User{"admin": admin}
	cookies := map[string]*http.Cookie{"admin": cookie}
	for _, role := range []string{"developer", "user", "visitor"} {
		input := map[string]string{"email": role + "@example.com", "name": role, "password": "test-password-123", "role": role}
		w = request("POST", "/api/v1/users", payload(t, input), cookie)
		status(t, w, 201)
		users[role] = resultUser(t, w)
		w = request("POST", "/api/v1/auth/login", payload(t, map[string]string{"email": input["email"], "password": input["password"]}), nil)
		status(t, w, 200)
		cookies[role] = w.Result().Cookies()[0]
	}
	// A destination fixture verifies token webhooks remain public and functional.
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.Copy(io.Discard, r.Body); w.WriteHeader(202) }))
	defer target.Close()
	route := map[string]any{"name": "RBAC fixture", "destination_url": target.URL, "body_mode": "original", "destination_method": "POST", "token": strings.Repeat("a", 32)}
	w = request("POST", "/api/v1/webhook-endpoints", payload(t, route), cookies["developer"])
	status(t, w, 201)
	var endpoint webhook.Endpoint
	json.Unmarshal(w.Body.Bytes(), &endpoint)
	public := httptest.NewRecorder()
	handler.ServeHTTP(public, httptest.NewRequest("GET", "/webhook?token="+strings.Repeat("a", 32)+"&event=external", nil))
	status(t, public, 200)
	for _, role := range []string{"admin", "developer", "user", "visitor"} {
		t.Run(role, func(t *testing.T) {
			c := cookies[role]
			write, test, remove, manage := 403, 403, 403, 403
			if role != "visitor" {
				write = 200
				test = 200
			}
			if role == "admin" || role == "developer" {
				remove = 204
				manage = 200
			}
			status(t, request("GET", "/api/v1/webhook-endpoints", "", c), 200)
			status(t, request("GET", "/api/v1/webhook-endpoints/"+endpoint.ID+"/sample", "", c), 200)
			status(t, request("PATCH", "/api/v1/webhook-endpoints/"+endpoint.ID, payload(t, route), c), write)
			status(t, request("POST", "/api/v1/webhook-preview", `{"body_mode":"original","sample_body":"{}","content_type":"application/json","destination_method":"POST"}`, c), test)
			captureStatus := test
			status(t, request("POST", "/api/v1/webhook-capture?token="+strings.Repeat("b", 32), "", c), captureStatus)
			stopStatus := 403
			if test == 200 {
				stopStatus = 204
			}
			status(t, request("DELETE", "/api/v1/webhook-capture?token="+strings.Repeat("b", 32), "", c), stopStatus)
			status(t, request("GET", "/api/v1/users", "", c), manage)
			status(t, request("GET", "/api/v1/session-templates", "", c), 200)
			status(t, request("GET", "/api/v1/webhook-sessions", "", c), 200)
			sessionInput := payload(t, map[string]any{"token": endpoint.Token, "metadatas": map[string]any{"customer": "Acme"}})
			sessionStatus := 403
			if test == 200 {
				sessionStatus = 201
			}
			status(t, request("POST", "/api/v1/webhook-sessions", sessionInput, c), sessionStatus)
			templateInput := payload(t, map[string]any{"name": "Customer", "metadatas": map[string]any{"customer": "Example"}})
			templateStatus := 403
			if write == 200 {
				templateStatus = 201
			}
			status(t, request("POST", "/api/v1/session-templates", templateInput, c), templateStatus)
			var sessionID, templateID string
			if err := db.QueryRow(`INSERT INTO bmsp_middleware_webhook_sessions(token_key,metadatas) VALUES(repeat('a',64),'{}') RETURNING id`).Scan(&sessionID); err != nil {
				t.Fatal(err)
			}
			if err := db.QueryRow(`INSERT INTO bmsp_middleware_session_templates(token_key,name,metadatas) VALUES(repeat('a',64),'Delete test','{}') RETURNING id`).Scan(&templateID); err != nil {
				t.Fatal(err)
			}
			status(t, request("GET", "/api/v1/webhook-sessions/"+sessionID, "", c), 200)
			status(t, request("PATCH", "/api/v1/webhook-sessions/"+sessionID, `{"metadatas":{"edited":true},"expiration_mode":"max_uses","max_uses":5}`, c), write)
			status(t, request("PATCH", "/api/v1/session-templates/"+templateID, templateInput, c), write)
			status(t, request("DELETE", "/api/v1/webhook-sessions/"+sessionID, "", c), remove)
			status(t, request("DELETE", "/api/v1/session-templates/"+templateID, "", c), remove)
			var deleteID string
			if err := db.QueryRow(`INSERT INTO bmsp_middleware_webhook_endpoints(name,token_hash) VALUES('delete test',gen_random_uuid()::text) RETURNING id`).Scan(&deleteID); err != nil {
				t.Fatal(err)
			}
			status(t, request("DELETE", "/api/v1/webhook-endpoints/"+deleteID, "", c), remove)
			w := request("PATCH", "/api/v1/auth/profile", payload(t, map[string]string{"name": "Profile " + role}), c)
			status(t, w, 200)
			if resultUser(t, w).ID != users[role].ID {
				t.Fatal("profile updated another user")
			}
			status(t, request("PATCH", "/api/v1/auth/profile", `{"name":"No","email":"different@example.com"}`, c), 403)
			if role != "admin" {
				status(t, request("PATCH", "/api/v1/auth/profile", `{"name":"No","role":"admin"}`, c), 403)
			}
		})
	}
	dev := cookies["developer"]
	adminEdit := payload(t, map[string]string{"email": admin.Email, "name": "Forbidden", "role": "admin"})
	status(t, request("PATCH", "/api/v1/users/"+admin.ID, adminEdit, dev), 403)
	status(t, request("DELETE", "/api/v1/users/"+admin.ID, "", dev), 403)
	status(t, request("PATCH", "/api/v1/users/"+users["user"].ID, `{"email":"user@example.com","name":"User","role":"admin"}`, dev), 403)
	status(t, request("POST", "/api/v1/users", `{"email":"forbidden@example.com","name":"Admin","password":"test-password-123","role":"admin"}`, dev), 403)
	status(t, request("POST", "/api/v1/users", `{"email":"dev-created@example.com","name":"Created","password":"test-password-123"}`, dev), 201)
	status(t, request("PATCH", "/api/v1/users/"+users["user"].ID, `{"email":"user@example.com","name":"Updated by Developer","role":"user"}`, dev), 200)
	status(t, request("PATCH", "/api/v1/users/"+admin.ID, `{"email":"admin@example.com","name":"Admin","role":"user"}`, cookie), 409)
	status(t, request("DELETE", "/api/v1/users/"+strings.ToUpper(admin.ID), "", cookie), 409)
	// Role changes affect existing cookies immediately.
	status(t, request("PATCH", "/api/v1/users/"+users["developer"].ID, `{"email":"developer@example.com","name":"Developer","role":"visitor"}`, cookie), 200)
	status(t, request("GET", "/api/v1/users", "", dev), 403)
	// Visitor can change only their own password; all their previous sessions stop working.
	visitor := cookies["visitor"]
	status(t, request("PATCH", "/api/v1/auth/profile", `{"name":"Visitor","password":"new-password-123","current_password":"wrong"}`, visitor), 403)
	w = request("PATCH", "/api/v1/auth/profile", `{"name":"Visitor","password":"new-password-123","current_password":"test-password-123"}`, visitor)
	status(t, w, 200)
	rotated := w.Result().Cookies()[0]
	status(t, request("GET", "/api/v1/auth/me", "", visitor), 401)
	status(t, request("GET", "/api/v1/auth/me", "", rotated), 200)
	status(t, request("POST", "/api/v1/auth/login", `{"email":"visitor@example.com","password":"test-password-123"}`, nil), 401)
	status(t, request("POST", "/api/v1/auth/login", `{"email":"visitor@example.com","password":"new-password-123"}`, nil), 200)
	status(t, request("POST", "/api/v1/auth/logout", "", rotated), 204)
	status(t, request("GET", "/api/v1/auth/me", "", rotated), 401)
	// Admin resets invalidate the target user's active cookie.
	status(t, request("PATCH", "/api/v1/users/"+users["user"].ID, `{"email":"user@example.com","name":"User","role":"user","password":"reset-password-123"}`, cookie), 200)
	status(t, request("GET", "/api/v1/auth/me", "", cookies["user"]), 401)
	// Both cross-origin reads and unsafe requests lacking the CSRF header are rejected.
	for _, check := range []struct{ method, path, origin, header string }{{"GET", "/api/v1/auth/me", "https://evil.example", "1"}, {"POST", "/api/v1/auth/logout", "http://localhost:3444", ""}} {
		r := httptest.NewRequest(check.method, check.path, nil)
		r.AddCookie(cookie)
		r.Header.Set("Origin", check.origin)
		r.Header.Set("X-CSRF-Protection", check.header)
		w = httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		status(t, w, 403)
	}
}

func TestFirstAdminRace(t *testing.T) {
	db, handler := authFixture(t)
	verified := accountRequest(handler, "POST", "/api/v1/auth/setup/verify", `{"secret":"test-register-secret-0123456789abcdef"}`, nil)
	status(t, verified, 200)
	proof := verified.Result().Cookies()[0]
	var group sync.WaitGroup
	codes := make(chan int, 2)
	for _, email := range []string{"a@example.com", "b@example.com"} {
		group.Add(1)
		go func(email string) {
			defer group.Done()
			w := accountRequest(handler, "POST", "/api/v1/auth/setup", `{"name":"Admin","password":"test-password-123","email":"`+email+`"}`, proof)
			codes <- w.Code
		}(email)
	}
	group.Wait()
	close(codes)
	created, conflict := 0, 0
	for code := range codes {
		if code == 201 {
			created++
		}
		if code == 409 {
			conflict++
		}
	}
	if created != 1 || conflict != 1 {
		t.Fatalf("setup race results: %d created, %d conflict", created, conflict)
	}
	var count int
	if err := db.QueryRow(`SELECT count(*) FROM bmsp_middleware_users WHERE role='admin'`).Scan(&count); err != nil || count != 1 {
		t.Fatal("multiple initial admins created")
	}
}
