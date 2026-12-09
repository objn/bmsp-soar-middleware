package router

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bmsp-soar-middleware/internal/modules/auth"
	"bmsp-soar-middleware/internal/platform/tenant"
)

// Runs the complete HTTP router against real PostgreSQL in a disposable schema.
func TestCustomerABPermissionMatrix(t *testing.T) {
	db, handler := authFixture(t)
	var rootID string
	if err := db.QueryRow(`INSERT INTO bmsp_middleware_users(email,name,password_hash,role,customer_id) VALUES('root@example.test','BMSP test admin','unused','admin',$1) RETURNING id`, tenant.BMSP).Scan(&rootID); err != nil {
		t.Fatal(err)
	}
	rootToken := strings.Repeat("r", 43)
	digest := sha256.Sum256([]byte(rootToken))
	if _, err := db.Exec(`INSERT INTO bmsp_middleware_sessions(token_hash,user_id,expires_at) VALUES($1,$2,NOW()+INTERVAL '1 hour')`, hex.EncodeToString(digest[:]), rootID); err != nil {
		t.Fatal(err)
	}
	root := &http.Cookie{Name: "bmsp_session", Value: rootToken}
	request := func(method, path string, body any, cookie *http.Cookie, scope, credential string) *httptest.ResponseRecorder {
		data := ""
		if body != nil {
			data = payload(t, body)
		}
		r := httptest.NewRequest(method, path, strings.NewReader(data))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-CSRF-Protection", "1")
		r.Header.Set("Origin", "http://localhost:3444")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		if scope != "" {
			r.Header.Set("X-Customer-ID", scope)
		}
		if credential != "" {
			r.Header.Set("auth", credential)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	decode := func(w *httptest.ResponseRecorder, target any) {
		t.Helper()
		if err := json.Unmarshal(w.Body.Bytes(), target); err != nil {
			t.Fatal(err)
		}
	}
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	defer target.Close()
	type account struct {
		user   auth.User
		cookie *http.Cookie
	}
	type resources struct {
		group, name, template, endpoint, session, file, token, hash string
		accounts                                                    map[string]account
	}
	createAccount := func(email, role, primary string, grants []string) account {
		input := map[string]any{"email": email, "name": email, "role": role, "password": "test-password-123", "customer_id": primary}
		if grants != nil {
			input["customer_ids"] = grants
		}
		w := request("POST", "/api/v1/users", input, root, "", "")
		status(t, w, 201)
		user := resultUser(t, w)
		w = request("POST", "/api/v1/auth/login", map[string]string{"email": email, "password": "test-password-123"}, nil, "", "")
		status(t, w, 200)
		return account{user, w.Result().Cookies()[0]}
	}
	groups := []resources{}
	for i, name := range []string{"A", "B"} {
		w := request("POST", "/api/v1/customers", map[string]string{"name": "Customer " + name}, root, "", "")
		status(t, w, 201)
		var group struct{ ID string }
		decode(w, &group)
		g := resources{group: group.ID, name: name, token: strings.Repeat(string(rune('a'+i)), 32), accounts: map[string]account{}}
		for _, role := range []string{"admin", "developer", "user", "visitor"} {
			g.accounts[role] = createAccount(strings.ToLower(name)+"-"+role+"@example.test", role, g.group, nil)
		}
		admin := g.accounts["admin"].cookie
		w = request("POST", "/api/v1/session-templates", map[string]any{"name": "Metadata " + name, "metadatas": map[string]string{"secret": "metadata-" + name}}, admin, "", "")
		status(t, w, 201)
		var meta struct{ ID string }
		decode(w, &meta)
		g.template = meta.ID
		w = request("POST", "/api/v1/webhook-endpoints", map[string]any{"name": "Webhook " + name, "destination_url": target.URL, "body_mode": "original", "token": g.token, "metadata_template_id": g.template}, admin, "", "")
		status(t, w, 201)
		var endpoint struct{ ID string }
		decode(w, &endpoint)
		g.endpoint = endpoint.ID
		w = request("POST", "/api/v1/webhook-sessions", map[string]any{"token": g.token, "metadatas": map[string]string{"secret": "session-" + name}}, admin, "", "")
		status(t, w, 201)
		var session struct{ Session string }
		decode(w, &session)
		g.session = session.Session
		w = request("POST", "/api/v1/raw-files", map[string]string{"name": "shared.txt", "content": "raw-secret-" + name}, admin, "", "")
		status(t, w, 201)
		var file struct{ ID, Token string }
		decode(w, &file)
		g.file, g.hash = file.ID, file.Token
		status(t, request("POST", "/webhook?token="+g.token+"&session="+g.session, map[string]string{"secret": "sample-" + name}, admin, "", ""), 200)
		groups = append(groups, g)
	}
	check := func(name string, expected int, call func() *httptest.ResponseRecorder) {
		t.Helper()
		t.Run(name, func(t *testing.T) { w := call(); status(t, w, expected); t.Logf("HTTP %d", w.Code) })
	}
	preview := map[string]any{"body_mode": "original", "destination_url": target.URL, "destination_method": "POST", "content_type": "application/json", "sample_body": "{}"}
	for i, own := range groups {
		other := groups[1-i]
		for _, role := range []string{"admin", "developer", "user", "visitor"} {
			actor := own.accounts[role]
			prefix := own.name + "/" + role + "/"
			write, testCode, remove, manage := 200, 200, 204, 200
			if role == "visitor" {
				write = 403
				testCode = 403
			}
			if role != "admin" && role != "developer" {
				remove = 403
				manage = 403
			}
			lists := []struct {
				path, ownID, otherID string
				expected             int
			}{
				{"/api/v1/customers", own.group, other.group, 200},
				{"/api/v1/users", own.accounts["user"].user.ID, other.accounts["user"].user.ID, manage},
				{"/api/v1/webhook-endpoints", own.endpoint, other.endpoint, 200},
				{"/api/v1/session-templates", own.template, other.template, 200},
				{"/api/v1/webhook-sessions", own.session, other.session, 200},
				{"/api/v1/raw-files", own.file, other.file, 200},
			}
			for _, list := range lists {
				t.Run(prefix+"visible"+list.path, func(t *testing.T) {
					w := request("GET", list.path, nil, actor.cookie, "", "")
					status(t, w, list.expected)
					if list.expected == 200 && (!strings.Contains(w.Body.String(), list.ownID) || strings.Contains(w.Body.String(), list.otherID)) {
						t.Fatal("list exposed another group or omitted own data")
					}
				})
			}
			reads := []string{"/api/v1/raw-files/", "/api/v1/webhook-sessions/", "/api/v1/webhook-endpoints/"}
			ownIDs := []string{own.file, own.session, own.endpoint + "/sample"}
			otherIDs := []string{other.file, other.session, other.endpoint + "/sample"}
			for j, path := range reads {
				check(prefix+"read-own"+path, 200, func() *httptest.ResponseRecorder { return request("GET", path+ownIDs[j], nil, actor.cookie, "", "") })
				check(prefix+"read-foreign"+path, 404, func() *httptest.ResponseRecorder { return request("GET", path+otherIDs[j], nil, actor.cookie, "", "") })
			}
			for _, path := range []string{"/api/v1/customers", "/api/v1/raw-files", "/api/v1/session-templates", "/api/v1/webhook-sessions", "/api/v1/webhook-endpoints"} {
				check(prefix+"spoof-customer"+path, 403, func() *httptest.ResponseRecorder { return request("GET", path, nil, actor.cookie, other.group, "") })
			}
			for _, kind := range []string{"raw-files", "session-templates", "webhook-sessions", "webhook-endpoints"} {
				ownID, otherID, method, body := own.file, other.file, "PUT", map[string]any{"content": "raw-secret-" + own.name + "-" + role}
				switch kind {
				case "session-templates":
					ownID, otherID, method = own.template, other.template, "PATCH"
					body = map[string]any{"name": "Metadata " + own.name, "metadatas": map[string]string{"secret": "metadata-" + own.name}}
				case "webhook-sessions":
					ownID, otherID, method = own.session, other.session, "PATCH"
					body = map[string]any{"metadatas": map[string]string{"secret": "session-" + own.name}}
				case "webhook-endpoints":
					ownID, otherID, method = own.endpoint, other.endpoint, "PATCH"
					body = map[string]any{"name": "Webhook " + own.name, "destination_url": target.URL, "body_mode": "original"}
				}
				check(prefix+"edit-own/"+kind, write, func() *httptest.ResponseRecorder {
					return request(method, "/api/v1/"+kind+"/"+ownID, body, actor.cookie, "", "")
				})
				denied := 404
				if write == 403 {
					denied = 403
				}
				check(prefix+"edit-foreign/"+kind, denied, func() *httptest.ResponseRecorder {
					return request(method, "/api/v1/"+kind+"/"+otherID, body, actor.cookie, "", "")
				})
				denied = 404
				if remove == 403 {
					denied = 403
				}
				check(prefix+"delete-foreign/"+kind, denied, func() *httptest.ResponseRecorder {
					return request("DELETE", "/api/v1/"+kind+"/"+otherID, nil, actor.cookie, "", "")
				})
			}
			check(prefix+"webhook-own", testCode, func() *httptest.ResponseRecorder {
				return request("POST", "/webhook?token="+own.token, map[string]string{"event": "own"}, actor.cookie, "", "")
			})
			check(prefix+"webhook-foreign", 403, func() *httptest.ResponseRecorder {
				return request("POST", "/webhook?token="+other.token, map[string]string{"event": "foreign"}, actor.cookie, "", "")
			})
			denied := 404
			if testCode == 403 {
				denied = 403
			}
			check(prefix+"saved-preview-foreign", denied, func() *httptest.ResponseRecorder {
				return request("POST", "/api/v1/webhook-endpoints/"+other.endpoint+"/preview", preview, actor.cookie, "", "")
			})
			check(prefix+"preview-own", testCode, func() *httptest.ResponseRecorder {
				return request("POST", "/api/v1/webhook-endpoints/"+own.endpoint+"/preview", preview, actor.cookie, "", "")
			})
			check(prefix+"capture-foreign", 403, func() *httptest.ResponseRecorder {
				return request("POST", "/api/v1/webhook-capture?token="+other.token, nil, actor.cookie, "", "")
			})
			sessionDenied := 400
			if testCode == 403 {
				sessionDenied = 403
			}
			check(prefix+"register-foreign-session", sessionDenied, func() *httptest.ResponseRecorder {
				return request("POST", "/api/v1/webhook-sessions", map[string]any{"token": other.token, "metadatas": map[string]string{"no": "access"}}, actor.cookie, "", "")
			})
			check(prefix+"edit-foreign-user", 403, func() *httptest.ResponseRecorder {
				return request("PATCH", "/api/v1/users/"+other.accounts["user"].user.ID, map[string]string{"name": "not allowed", "email": other.accounts["user"].user.Email}, actor.cookie, "", "")
			})
			check(prefix+"delete-foreign-user", 403, func() *httptest.ResponseRecorder {
				return request("DELETE", "/api/v1/users/"+other.accounts["user"].user.ID, nil, actor.cookie, "", "")
			})
			check(prefix+"self-grant-foreign", 403, func() *httptest.ResponseRecorder {
				return request("PATCH", "/api/v1/auth/profile", map[string]any{"name": actor.user.Name, "customer_ids": []string{own.group, other.group}}, actor.cookie, "", "")
			})
			// Read-only roles must not acquire cookie-authenticated management writes.
			createCode := 201
			if write == 403 {
				createCode = 403
			}
			check(prefix+"create-own-file", createCode, func() *httptest.ResponseRecorder {
				return request("POST", "/api/v1/raw-files", map[string]string{"name": role + ".txt", "content": "owned"}, actor.cookie, "", "")
			})
			check(prefix+"external-read-own", 200, func() *httptest.ResponseRecorder {
				return request("GET", "/raw-files/shared.txt", nil, actor.cookie, "", own.hash)
			})
			check(prefix+"external-read-foreign-with-correct-hash", 403, func() *httptest.ResponseRecorder {
				return request("GET", "/raw-files/shared.txt", nil, actor.cookie, "", other.hash)
			})
			for _, method := range []string{"POST", "PUT", "PATCH"} {
				allowed := 204
				if role == "visitor" {
					allowed = 403
				}
				check(prefix+"external-write-own/"+method, allowed, func() *httptest.ResponseRecorder {
					return request(method, "/raw-files/shared.txt", map[string]string{"secret": "raw-secret-" + own.name}, actor.cookie, "", own.hash)
				})
				check(prefix+"external-write-foreign/"+method, 403, func() *httptest.ResponseRecorder {
					return request(method, "/raw-files/shared.txt", map[string]string{"secret": "cross-group"}, actor.cookie, "", other.hash)
				})
			}
			if role == "admin" || role == "developer" {
				check(prefix+"delete-own-file", 204, func() *httptest.ResponseRecorder {
					w := request("POST", "/api/v1/raw-files", map[string]string{"name": "delete-" + role + ".txt", "content": "owned"}, actor.cookie, "", "")
					status(t, w, 201)
					var f struct{ ID string }
					decode(w, &f)
					return request("DELETE", "/api/v1/raw-files/"+f.ID, nil, actor.cookie, "", "")
				})
			}
		}
	}
	a, b := groups[0], groups[1]
	for _, g := range groups {
		check(g.name+"/cannot-add-special-member", 403, func() *httptest.ResponseRecorder {
			return request("POST", "/api/v1/users", map[string]any{"email": "forbidden-" + g.name + "@example.test", "name": "Forbidden", "password": "test-password-123", "customer_id": tenant.BMSP}, g.accounts["admin"].cookie, "", "")
		})
		check(g.name+"/cannot-create-customer", 403, func() *httptest.ResponseRecorder {
			return request("POST", "/api/v1/customers", map[string]string{"name": "forbidden"}, g.accounts["admin"].cookie, "", "")
		})
	}
	multi := createAccount("ab-user@example.test", "user", a.group, []string{a.group, b.group})
	for _, g := range groups {
		check("AB/read-"+g.name, 200, func() *httptest.ResponseRecorder {
			return request("GET", "/api/v1/raw-files/"+g.file, nil, multi.cookie, "", "")
		})
		check("AB/select-"+g.name, 200, func() *httptest.ResponseRecorder {
			return request("GET", "/api/v1/raw-files", nil, multi.cookie, g.group, "")
		})
		check("AB/read-session-"+g.name, 200, func() *httptest.ResponseRecorder {
			return request("GET", "/api/v1/webhook-sessions/"+g.session, nil, multi.cookie, "", "")
		})
		check("AB/read-sample-"+g.name, 200, func() *httptest.ResponseRecorder {
			return request("GET", "/api/v1/webhook-endpoints/"+g.endpoint+"/sample", nil, multi.cookie, "", "")
		})
		check("AB/external-read-"+g.name, 200, func() *httptest.ResponseRecorder {
			return request("GET", "/raw-files/shared.txt", nil, multi.cookie, "", g.hash)
		})
		for _, method := range []string{"POST", "PUT", "PATCH"} {
			check("AB/external-write-"+g.name+"/"+method, 204, func() *httptest.ResponseRecorder {
				return request(method, "/raw-files/shared.txt", map[string]string{"secret": "raw-secret-" + g.name}, multi.cookie, "", g.hash)
			})
		}
	}
	check("AB/external-selected-A-blocks-B", 403, func() *httptest.ResponseRecorder {
		return request("GET", "/raw-files/shared.txt", nil, multi.cookie, a.group, b.hash)
	})
	check("AB/role-still-blocks-delete", 403, func() *httptest.ResponseRecorder {
		return request("DELETE", "/api/v1/raw-files/"+a.file, nil, multi.cookie, a.group, "")
	})
	check("AB/partial-admin-cannot-edit", 403, func() *httptest.ResponseRecorder {
		return request("PATCH", "/api/v1/users/"+multi.user.ID, map[string]string{"name": "Forbidden", "email": multi.user.Email}, a.accounts["admin"].cookie, "", "")
	})
	check("AB/revoke-B", 200, func() *httptest.ResponseRecorder {
		return request("PATCH", "/api/v1/users/"+multi.user.ID, map[string]any{"name": multi.user.Name, "email": multi.user.Email, "customer_ids": []string{a.group}}, root, "", "")
	})
	check("AB/old-cookie-cannot-select-revoked-B", 403, func() *httptest.ResponseRecorder {
		return request("GET", "/api/v1/raw-files", nil, multi.cookie, b.group, "")
	})
	check("AB/old-cookie-cannot-read-revoked-B", 404, func() *httptest.ResponseRecorder {
		return request("GET", "/api/v1/raw-files/"+b.file, nil, multi.cookie, "", "")
	})
	check("AB/external-revoked-B-read", 403, func() *httptest.ResponseRecorder {
		return request("GET", "/raw-files/shared.txt", nil, multi.cookie, "", b.hash)
	})
	for _, method := range []string{"POST", "PUT", "PATCH"} {
		check("AB/external-revoked-B-write/"+method, 403, func() *httptest.ResponseRecorder {
			return request(method, "/raw-files/shared.txt", map[string]string{"secret": "revoked"}, multi.cookie, "", b.hash)
		})
	}
	// A file hash is necessary but no longer grants access without login and RBAC.
	check("external/hash-alone-without-login", 401, func() *httptest.ResponseRecorder {
		return request("GET", "/raw-files/shared.txt", nil, nil, "", b.hash)
	})
	for _, method := range []string{"POST", "PUT", "PATCH"} {
		check("external/no-session/"+method, 401, func() *httptest.ResponseRecorder {
			return request(method, "/raw-files/shared.txt", nil, nil, "", b.hash)
		})
	}
	check("external/raw-missing-key", 401, func() *httptest.ResponseRecorder {
		return request("GET", "/raw-files/shared.txt", nil, a.accounts["user"].cookie, "", "")
	})
	check("external/raw-wrong-key", 401, func() *httptest.ResponseRecorder {
		return request("GET", "/raw-files/shared.txt", nil, a.accounts["user"].cookie, "", strings.Repeat("0", 64))
	})
	t.Run("external/same-name-keys-stay-separate", func(t *testing.T) {
		for _, g := range groups {
			w := request("GET", "/raw-files/shared.txt", nil, g.accounts["user"].cookie, "", g.hash)
			status(t, w, 200)
			if !strings.Contains(w.Body.String(), "raw-secret-"+g.name) {
				t.Fatal("file key resolved to another customer")
			}
		}
	})
	check("external/A-cookie-with-B-file-key-is-blocked", 403, func() *httptest.ResponseRecorder {
		return request("GET", "/raw-files/shared.txt", nil, a.accounts["user"].cookie, "", b.hash)
	})
	t.Run("external/visitor-can-read-own-hash-without-gaining-write-permission", func(t *testing.T) {
		w := request("GET", "/api/v1/raw-files", nil, a.accounts["visitor"].cookie, "", "")
		status(t, w, 200)
		var files []struct{ ID, Token string }
		decode(w, &files)
		found := false
		for _, file := range files {
			if file.ID == a.file && file.Token == a.hash {
				found = true
			}
		}
		if !found {
			t.Fatal("Visitor should still be able to read file details in their own customer")
		}
	})
	check("external/visitor-with-file-key-cannot-write", 403, func() *httptest.ResponseRecorder {
		return request("PUT", "/raw-files/shared.txt", map[string]string{"via": "external-key"}, a.accounts["visitor"].cookie, "", a.hash)
	})
	check("external/visitor-with-own-key-can-read", 200, func() *httptest.ResponseRecorder {
		return request("GET", "/raw-files/shared.txt", nil, a.accounts["visitor"].cookie, "", a.hash)
	})
	check("external/unsafe-write-requires-CSRF-header", 403, func() *httptest.ResponseRecorder {
		r := httptest.NewRequest("PUT", "/raw-files/shared.txt", strings.NewReader("blocked"))
		r.AddCookie(a.accounts["user"].cookie)
		r.Header.Set("auth", a.hash)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	})
	check("external/cross-origin-read-is-blocked", 403, func() *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/raw-files/shared.txt", nil)
		r.AddCookie(a.accounts["user"].cookie)
		r.Header.Set("auth", a.hash)
		r.Header.Set("Origin", "https://untrusted.example")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	})
	check("external/non-browser-client-with-cookie-is-allowed", 200, func() *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/raw-files/shared.txt", nil)
		r.AddCookie(a.accounts["user"].cookie)
		r.Header.Set("auth", a.hash)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	})
	check("external/B-webhook-token-without-login", 200, func() *httptest.ResponseRecorder {
		return request("POST", "/webhook?token="+b.token, map[string]string{"event": "external"}, nil, "", "")
	})
	for _, g := range groups {
		check(fmt.Sprintf("BMSP/read-%s", g.name), 200, func() *httptest.ResponseRecorder {
			return request("GET", "/api/v1/raw-files/"+g.file, nil, root, "", "")
		})
		check(fmt.Sprintf("BMSP/external-read-%s", g.name), 200, func() *httptest.ResponseRecorder {
			return request("GET", "/raw-files/shared.txt", nil, root, "", g.hash)
		})
	}
	for _, list := range []struct{ path, aID, bID string }{
		{"/api/v1/customers", a.group, b.group}, {"/api/v1/users", a.accounts["user"].user.ID, b.accounts["user"].user.ID},
		{"/api/v1/webhook-endpoints", a.endpoint, b.endpoint}, {"/api/v1/session-templates", a.template, b.template},
		{"/api/v1/webhook-sessions", a.session, b.session}, {"/api/v1/raw-files", a.file, b.file},
	} {
		t.Run("BMSP/global-list"+list.path, func(t *testing.T) {
			w := request("GET", list.path, nil, root, "", "")
			status(t, w, 200)
			if !strings.Contains(w.Body.String(), list.aID) || !strings.Contains(w.Body.String(), list.bID) {
				t.Fatal("BMSP omitted an allowed group")
			}
		})
	}
	// Role/session changes must apply to external requests using the same cookie.
	check("external/demote-user-to-visitor", 200, func() *httptest.ResponseRecorder {
		return request("PATCH", "/api/v1/users/"+a.accounts["user"].user.ID, map[string]string{"email": a.accounts["user"].user.Email, "name": "Demoted", "role": "visitor"}, root, "", "")
	})
	check("external/old-cookie-uses-current-role", 403, func() *httptest.ResponseRecorder {
		return request("PUT", "/raw-files/shared.txt", map[string]string{"blocked": "role changed"}, a.accounts["user"].cookie, "", a.hash)
	})
	check("external/logout", 204, func() *httptest.ResponseRecorder {
		return request("POST", "/api/v1/auth/logout", nil, a.accounts["visitor"].cookie, "", "")
	})
	check("external/logged-out-cookie-is-blocked", 401, func() *httptest.ResponseRecorder {
		return request("GET", "/raw-files/shared.txt", nil, a.accounts["visitor"].cookie, "", a.hash)
	})
	expiredValue := strings.Repeat("x", 43)
	expiredDigest := sha256.Sum256([]byte(expiredValue))
	if _, err := db.Exec(`INSERT INTO bmsp_middleware_sessions(token_hash,user_id,expires_at) VALUES($1,$2,NOW()-INTERVAL '1 minute')`, hex.EncodeToString(expiredDigest[:]), a.accounts["user"].user.ID); err != nil {
		t.Fatal(err)
	}
	check("external/expired-cookie-is-blocked", 401, func() *httptest.ResponseRecorder {
		return request("GET", "/raw-files/shared.txt", nil, &http.Cookie{Name: "bmsp_session", Value: expiredValue}, "", a.hash)
	})
}
