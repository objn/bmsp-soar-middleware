package router

import (
	"bmsp-soar-middleware/internal/platform/tenant"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestCustomerIsolationAndRawFiles(t *testing.T) {
	db, handler := authFixture(t)
	const other = "00000000-0000-4000-8000-000000000003"
	if _, err := db.Exec(`INSERT INTO bmsp_middleware_customers(id,name) VALUES($1,'Other')`, other); err != nil {
		t.Fatal(err)
	}
	// Seed authenticated identities directly so this exercises authorization, not login throttling.
	seed := func(name, role, customer string) *http.Cookie {
		t.Helper()
		var id string
		if err := db.QueryRow(`INSERT INTO bmsp_middleware_users(email,name,role,password_hash,customer_id) VALUES($1,$2,$3,'unused',$4) RETURNING id`, name+"@example.com", name, role, customer).Scan(&id); err != nil {
			t.Fatal(err)
		}
		token := strings.Repeat(name[:1], 43)
		sum := sha256.Sum256([]byte(token))
		if _, err := db.Exec(`INSERT INTO bmsp_middleware_sessions(token_hash,user_id,expires_at) VALUES($1,$2,NOW()+INTERVAL '1 hour')`, hex.EncodeToString(sum[:]), id); err != nil {
			t.Fatal(err)
		}
		return &http.Cookie{Name: "bmsp_session", Value: token}
	}
	global := seed("global", "admin", tenant.BMSP)
	a := seed("alice", "admin", tenant.Default)
	b := seed("bob", "admin", other)
	visitor := seed("visitor", "visitor", tenant.Default)
	dev := seed("developer", "developer", tenant.BMSP)
	req := func(method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
		return accountRequest(handler, method, path, body, cookie)
	}
	status(t, req("POST", "/api/v1/raw-files/token", "", nil), 401)
	status(t, req("POST", "/api/v1/raw-files/token", "", visitor), 403)
	credentialResponse := req("POST", "/api/v1/raw-files/token", "", a)
	status(t, credentialResponse, 200)
	var credential struct{ Token string }
	if err := json.Unmarshal(credentialResponse.Body.Bytes(), &credential); err != nil {
		t.Fatal(err)
	}
	if len(credential.Token) != 64 {
		t.Fatal("draft hash must be SHA-256 hex")
	}
	empty := req("GET", "/api/v1/raw-files", "", a)
	status(t, empty, 200)
	if strings.TrimSpace(empty.Body.String()) != "[]" {
		t.Fatal("generating a hash created a file")
	}
	status(t, req("POST", "/api/v1/raw-files", `{"name":"invalid.txt","content":"bad","token":"bad"}`, a), 400)
	w := req("POST", "/api/v1/raw-files", payload(t, map[string]string{"name": "data.txt", "content": "first", "token": credential.Token}), a)
	status(t, w, 201)
	var file struct{ ID, Token, Content string }
	if err := json.Unmarshal(w.Body.Bytes(), &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Token) != 64 || file.Token != credential.Token {
		t.Fatal("token must be SHA-256 hex")
	}
	status(t, req("PUT", "/api/v1/raw-files/"+file.ID, payload(t, map[string]string{"content": "no", "token": strings.Repeat("0", 64)}), a), 400)
	path := "/api/v1/raw-files/" + file.ID
	scoped := func(cookie *http.Cookie, customer string, paths ...string) *httptest.ResponseRecorder {
		path := "/api/v1/raw-files"
		if len(paths) > 0 {
			path = paths[0]
		}
		r := httptest.NewRequest("GET", path, nil)
		r.AddCookie(cookie)
		r.Header.Set("X-Customer-ID", customer)
		out := httptest.NewRecorder()
		handler.ServeHTTP(out, r)
		return out
	}
	status(t, scoped(a, other), 403)
	status(t, scoped(global, other), 200)
	if strings.Contains(scoped(global, other).Body.String(), file.ID) {
		t.Fatal("global scope selector ignored")
	}
	for _, path := range []string{"/api/v1/customers", "/api/v1/users"} {
		w := scoped(global, tenant.Default, path)
		status(t, w, 200)
		var records []map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &records); err != nil {
			t.Fatal(err)
		}
		if len(records) == 0 {
			t.Fatal("selected customer unexpectedly empty")
		}
		for _, record := range records {
			owner := record["customer_id"]
			if path == "/api/v1/customers" {
				owner = record["id"]
			}
			if owner != tenant.Default {
				t.Fatalf("selected Default Customer contains another group: %v", owner)
			}
		}
		status(t, scoped(a, other, path), 403)
		all := scoped(global, "", path)
		status(t, all, 200)
		if !strings.Contains(all.Body.String(), tenant.BMSP) {
			t.Fatal("clearing selector did not restore global visibility")
		}
	}
	for _, method := range []string{"GET", "POST", "PUT", "PATCH", "DELETE"} {
		body := `{"content":"stolen"}`
		if method == "GET" || method == "DELETE" {
			body = ""
		}
		status(t, req(method, path, body, b), 404)
	}
	status(t, req("GET", path, "", global), 200)
	status(t, req("PUT", path, `{"content":"no"}`, visitor), 403)
	w = req("GET", "/api/v1/raw-files", "", b)
	status(t, w, 200)
	if strings.Contains(w.Body.String(), file.ID) {
		t.Fatal("cross-customer list leak")
	}
	// Same name is allowed in another customer; each file has its own credential.
	status(t, req("POST", "/api/v1/raw-files", `{"name":"data.txt","content":"other"}`, b), 201)
	duplicate := req("POST", "/api/v1/raw-files", `{"name":"data.txt","content":"duplicate"}`, a)
	status(t, duplicate, 409)
	var conflict struct {
		Existing struct {
			ID, Token  string
			CustomerID string `json:"customer_id"`
		} `json:"existing_file"`
	}
	if err := json.Unmarshal(duplicate.Body.Bytes(), &conflict); err != nil {
		t.Fatal(err)
	}
	if conflict.Existing.ID != file.ID || conflict.Existing.Token != file.Token || conflict.Existing.CustomerID != tenant.Default {
		t.Fatal("duplicate confirmation targets a file from the wrong customer")
	}
	unchanged := req("GET", path, "", a)
	status(t, unchanged, 200)
	var original struct{ Content string }
	json.Unmarshal(unchanged.Body.Bytes(), &original)
	if original.Content != "first" {
		t.Fatal("duplicate create changed content without confirmation")
	}
	external := func(method, name, token, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/raw-files/"+name, strings.NewReader(body))
		r.AddCookie(a)
		r.Header.Set("X-CSRF-Protection", "1")
		if token != "" {
			r.Header.Set("auth", token)
		}
		out := httptest.NewRecorder()
		handler.ServeHTTP(out, r)
		return out
	}
	status(t, external("GET", "data.txt", "", ""), 401)
	status(t, external("GET", "DATA.txt", file.Token, ""), 401)
	status(t, external("GET", "data.txt", strings.Repeat("0", 64), ""), 401)
	for _, method := range []string{"POST", "PUT"} {
		status(t, external(method, "data.txt", file.Token, method), 204)
		got := external("GET", "data.txt", file.Token, "")
		status(t, got, 200)
		if got.Body.String() != method {
			t.Fatal("POST and PUT must replace content")
		}
	}
	status(t, external("PATCH", "data.txt", file.Token, "+tail"), 204)
	if got := external("GET", "data.txt", file.Token, "").Body.String(); got != "PUT+tail" {
		t.Fatalf("append: %s", got)
	}
	var wg sync.WaitGroup
	codes := make(chan int, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); codes <- external("PATCH", "data.txt", file.Token, "x").Code }()
	}
	wg.Wait()
	close(codes)
	for code := range codes {
		if code != 204 {
			t.Fatalf("concurrent append: %d", code)
		}
	}
	if got := external("GET", "data.txt", file.Token, "").Body.String(); got != "PUT+tail"+strings.Repeat("x", 8) {
		t.Fatal("concurrent append lost data")
	}
	status(t, external("PUT", "data.txt", file.Token, strings.Repeat("x", 1<<20)), 204)
	status(t, external("PATCH", "data.txt", file.Token, "x"), 413)
	status(t, external("PUT", "data.txt", file.Token, strings.Repeat("x", (1<<20)+1)), 413)
	// Membership in BMSP requires both special-group membership and Admin role.
	createUser := func(customer string) string {
		return fmt.Sprintf(`{"email":"new@example.com","name":"New","password":"test-password-123","customer_id":%q}`, customer)
	}
	status(t, req("POST", "/api/v1/users", createUser(tenant.BMSP), a), 403)
	status(t, req("POST", "/api/v1/users", createUser(tenant.BMSP), dev), 403)
	status(t, req("POST", "/api/v1/users", createUser(tenant.BMSP), global), 201)
	w = req("GET", "/api/v1/users", "", a)
	if strings.Contains(w.Body.String(), "bob@example.com") || strings.Contains(w.Body.String(), "global@example.com") {
		t.Fatal("user list leak")
	}
	status(t, req("POST", "/api/v1/customers", `{"name":"Forbidden"}`, a), 403)
	status(t, req("POST", "/api/v1/customers", `{"name":"New Customer"}`, global), 201)
	status(t, req("DELETE", "/api/v1/customers/"+other, "", global), 409)
	// Metadata and webhook/session ownership must also be checked on direct IDs.
	w = req("POST", "/api/v1/session-templates", `{"name":"Private metadata","metadatas":{"secret":true}}`, a)
	status(t, w, 201)
	var metadata struct{ ID string }
	json.Unmarshal(w.Body.Bytes(), &metadata)
	status(t, req("PATCH", "/api/v1/session-templates/"+metadata.ID, `{"name":"stolen","metadatas":{}}`, b), 404)
	status(t, req("DELETE", "/api/v1/session-templates/"+metadata.ID, "", b), 404)
	token := strings.Repeat("a", 32)
	w = req("POST", "/api/v1/webhook-endpoints", fmt.Sprintf(`{"name":"Private route","destination_url":"https://example.com","token":%q}`, token), a)
	status(t, w, 201)
	var endpoint struct{ ID string }
	json.Unmarshal(w.Body.Bytes(), &endpoint)
	status(t, req("DELETE", "/api/v1/webhook-endpoints/"+endpoint.ID, "", b), 404)
	status(t, req("GET", "/api/v1/webhook-endpoints/"+endpoint.ID+"/sample", "", b), 404)
	status(t, req("POST", "/api/v1/webhook-capture?token="+token, "", b), 403)
	status(t, req("POST", "/webhook?token="+token, `{}`, b), 403)
	w = req("POST", "/webhook/sessions?token="+token, `{"metadatas":{"source":"external"}}`, nil)
	status(t, w, 201)
	var session struct{ Session string }
	json.Unmarshal(w.Body.Bytes(), &session)
	status(t, req("GET", "/api/v1/webhook-sessions/"+session.Session, "", a), 200)
	status(t, req("GET", "/api/v1/webhook-sessions/"+session.Session, "", b), 404)
	status(t, req("PATCH", "/api/v1/webhook-sessions/"+session.Session, `{"metadatas":{}}`, b), 404)
	status(t, req("DELETE", "/api/v1/webhook-sessions/"+session.Session, "", b), 404)
	// Draft capture ownership applies before a webhook is saved as well.
	draft := strings.Repeat("b", 32)
	status(t, req("POST", "/api/v1/webhook-capture?token="+draft, "", a), 200)
	for _, method := range []string{"GET", "POST", "DELETE"} {
		status(t, req(method, "/api/v1/webhook-capture?token="+draft, "", b), 403)
	}
	status(t, req("POST", "/api/v1/webhook-sessions", fmt.Sprintf(`{"token":%q,"metadatas":{}}`, draft), b), 400)
	status(t, req("DELETE", path, "", a), 204)
	status(t, external("GET", "data.txt", file.Token, ""), 401)
}
