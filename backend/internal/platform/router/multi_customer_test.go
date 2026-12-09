package router

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bmsp-soar-middleware/internal/modules/auth"
	"bmsp-soar-middleware/internal/platform/tenant"
)

func TestMultiCustomerAccessAndRevocation(t *testing.T) {
	db, handler := authFixture(t)
	var globalID string
	if err := db.QueryRow(`INSERT INTO bmsp_middleware_users(email,name,password_hash,role,customer_id) VALUES('global@example.com','Global','unused','admin',$1) RETURNING id`, tenant.BMSP).Scan(&globalID); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("g", 43)
	sum := sha256.Sum256([]byte(token))
	if _, err := db.Exec(`INSERT INTO bmsp_middleware_sessions(token_hash,user_id,expires_at) VALUES($1,$2,NOW()+INTERVAL '1 hour')`, hex.EncodeToString(sum[:]), globalID); err != nil {
		t.Fatal(err)
	}
	global := &http.Cookie{Name: "bmsp_session", Value: token}
	request := func(method, path string, body any, cookie *http.Cookie, scope string) *httptest.ResponseRecorder {
		raw := ""
		if body != nil {
			raw = payload(t, body)
		}
		r := httptest.NewRequest(method, path, strings.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-CSRF-Protection", "1")
		r.Header.Set("X-Customer-ID", scope)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	createGroup := func(name string) string {
		w := request("POST", "/api/v1/customers", map[string]string{"name": name}, global, "")
		status(t, w, 201)
		var group struct{ ID string }
		json.Unmarshal(w.Body.Bytes(), &group)
		return group.ID
	}
	b, c := createGroup("Customer B"), createGroup("Customer C")
	input := map[string]any{"name": "Multi Admin", "email": "multi@example.com", "password": "test-password-123", "role": "admin", "customer_id": tenant.Default, "customer_ids": []string{tenant.Default, b}}
	w := request("POST", "/api/v1/users", input, global, "")
	status(t, w, 201)
	multi := resultUser(t, w)
	if len(multi.CustomerIDs) != 2 {
		t.Fatal("access list not returned")
	}
	w = request("POST", "/api/v1/auth/login", map[string]string{"email": multi.Email, "password": "test-password-123"}, nil, "")
	status(t, w, 200)
	cookie := w.Result().Cookies()[0]
	if len(resultUser(t, w).CustomerIDs) != 2 {
		t.Fatal("login omitted customer access")
	}
	w = request("GET", "/api/v1/customers", nil, cookie, "")
	status(t, w, 200)
	if !strings.Contains(w.Body.String(), b) || !strings.Contains(w.Body.String(), tenant.Default) || strings.Contains(w.Body.String(), c) || strings.Contains(w.Body.String(), tenant.BMSP) {
		t.Fatal("visible group union is incorrect")
	}
	status(t, request("GET", "/api/v1/raw-files", nil, cookie, c), 403)
	status(t, request("GET", "/api/v1/raw-files", nil, cookie, tenant.BMSP), 403)
	w = request("POST", "/api/v1/raw-files", map[string]string{"name": "shared.txt", "content": "B"}, cookie, b)
	status(t, w, 201)
	var shared struct {
		ID         string
		CustomerID string `json:"customer_id"`
	}
	json.Unmarshal(w.Body.Bytes(), &shared)
	if shared.CustomerID != b {
		t.Fatal("write did not use selected customer")
	}
	status(t, request("GET", "/api/v1/raw-files/"+shared.ID, nil, cookie, ""), 200)
	w = request("GET", "/api/v1/raw-files", nil, cookie, tenant.Default)
	status(t, w, 200)
	if strings.Contains(w.Body.String(), shared.ID) {
		t.Fatal("selected scope ignored")
	}
	status(t, request("PATCH", "/api/v1/auth/profile", map[string]any{"name": "Multi renamed"}, cookie, ""), 200)
	w = request("GET", "/api/v1/auth/me", nil, cookie, "")
	status(t, w, 200)
	if len(resultUser(t, w).CustomerIDs) != 2 {
		t.Fatal("profile edit lost additional access")
	}
	status(t, request("PATCH", "/api/v1/auth/profile", map[string]any{"name": "Escalate", "customer_ids": []string{tenant.Default, b, c}}, cookie, ""), 403)
	status(t, request("PATCH", "/api/v1/users/"+multi.ID, map[string]any{"name": "Escalate", "email": multi.Email, "customer_ids": []string{tenant.Default, b, c}}, cookie, ""), 403)
	// A manager of B sees a member shared with A, but cannot edit that member's
	// global identity and thereby acquire control over the inaccessible A group.
	input = map[string]any{"name": "B manager", "email": "b@example.com", "password": "test-password-123", "role": "admin", "customer_id": b}
	w = request("POST", "/api/v1/users", input, global, "")
	status(t, w, 201)
	w = request("POST", "/api/v1/auth/login", map[string]string{"email": "b@example.com", "password": "test-password-123"}, nil, "")
	status(t, w, 200)
	manager := w.Result().Cookies()[0]
	w = request("GET", "/api/v1/users", nil, manager, "")
	status(t, w, 200)
	var roster []auth.User
	json.Unmarshal(w.Body.Bytes(), &roster)
	found := false
	for _, u := range roster {
		if u.ID == multi.ID {
			found = true
			if u.Manageable == nil || *u.Manageable {
				t.Fatal("partial manager can edit multi-group identity")
			}
		}
	}
	if !found {
		t.Fatal("shared member missing from B roster")
	}
	status(t, request("DELETE", "/api/v1/users/"+multi.ID, nil, manager, ""), 403)
	status(t, request("PATCH", "/api/v1/users/"+multi.ID, map[string]any{"name": "No", "email": multi.Email}, manager, ""), 403)
	// Additional grants cannot turn a normal account into a global BMSP member.
	status(t, request("PATCH", "/api/v1/users/"+multi.ID, map[string]any{"name": "No", "email": multi.Email, "customer_ids": []string{tenant.Default, tenant.BMSP}}, global, ""), 403)
	status(t, request("PATCH", "/api/v1/users/"+multi.ID, map[string]any{"name": "No", "email": multi.Email, "customer_ids": []string{tenant.Default, "00000000-0000-4000-8000-000000000099"}}, global, ""), 400)
	// Browser capture and metadata use the same access union, including extra B.
	captureToken := strings.Repeat("a", 32)
	status(t, request("POST", "/api/v1/webhook-capture?token="+captureToken, nil, cookie, b), 200)
	status(t, request("GET", "/api/v1/webhook-capture?token="+captureToken, nil, cookie, ""), 200)
	status(t, request("POST", "/api/v1/session-templates", map[string]any{"name": "B metadata", "metadatas": map[string]any{"b": true}}, cookie, b), 201)
	status(t, request("DELETE", "/api/v1/customers/"+b, nil, global, ""), 409)
	// Revocation takes effect with the existing login cookie on its next request.
	w = request("PATCH", "/api/v1/users/"+multi.ID, map[string]any{"name": "Multi", "email": multi.Email, "customer_ids": []string{tenant.Default}}, global, "")
	status(t, w, 200)
	status(t, request("GET", "/api/v1/raw-files", nil, cookie, b), 403)
	status(t, request("GET", "/api/v1/raw-files/"+shared.ID, nil, cookie, ""), 404)
	status(t, request("GET", "/api/v1/webhook-capture?token="+captureToken, nil, cookie, ""), 403)
	w = request("GET", "/api/v1/customers", nil, cookie, "")
	status(t, w, 200)
	if strings.Contains(w.Body.String(), b) {
		t.Fatal("revoked customer still visible")
	}
	w = request("GET", "/api/v1/auth/me", nil, cookie, "")
	status(t, w, 200)
	if len(resultUser(t, w).CustomerIDs) != 1 {
		t.Fatal("session retained revoked access")
	}
}
