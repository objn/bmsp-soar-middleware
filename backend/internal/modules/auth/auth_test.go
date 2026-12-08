package auth

import (
	"bmsp-soar-middleware/internal/platform/tenant"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestPermissions(t *testing.T) {
	for _, role := range []string{"admin", "developer", "user", "visitor", "unknown"} {
		for _, permission := range []string{"read", "write", "test", "delete", "users"} {
			expected := role == "admin" || role == "developer" || role == "user" && (permission == "read" || permission == "write" || permission == "test") || role == "visitor" && permission == "read"
			if Can(role, permission) != expected {
				t.Errorf("%s / %s", role, permission)
			}
		}
	}
	if CanManage(User{Role: "developer"}, User{Role: "admin"}) {
		t.Fatal("Developer can modify Admin")
	}
	if !CanManage(User{Role: "admin"}, User{Role: "admin"}) {
		t.Fatal("Admin cannot manage Admin")
	}
	if validPassword("short") || validPassword(string(make([]byte, 73))) {
		t.Fatal("invalid password accepted")
	}
}

func TestCustomerManagementPermissions(t *testing.T) {
	regular := User{Role: "admin", CustomerID: tenant.Default}
	special := User{Role: "admin", CustomerID: tenant.BMSP}
	other := User{Role: "user", CustomerID: "00000000-0000-4000-8000-000000000003"}
	if CanManage(regular, other) || CanManage(regular, special) {
		t.Fatal("regular Admin escaped customer scope")
	}
	if !CanManage(special, other) {
		t.Fatal("BMSP Admin must manage other customers")
	}
	if CanManage(User{Role: "developer", CustomerID: tenant.BMSP}, User{Role: "user", CustomerID: tenant.BMSP}) {
		t.Fatal("non-Admin can manage special group members")
	}
}

func TestRegisterProof(t *testing.T) {
	const secret = "test-register-secret-0123456789abcdef"
	h := &Handler{setupSecret: secret}
	for _, tc := range []struct {
		name    string
		expires int64
		key     string
		want    bool
	}{
		{"valid", time.Now().Add(4 * time.Minute).Unix(), secret, true},
		{"expired", time.Now().Add(-time.Minute).Unix(), secret, false},
		{"forged", time.Now().Add(time.Minute).Unix(), "wrong", false},
		{"future expiry", time.Now().Add(time.Hour).Unix(), secret, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload := strconv.FormatInt(tc.expires, 10) + "." + strings.Repeat("a", 32)
			mac := hmac.New(sha256.New, []byte(tc.key))
			mac.Write([]byte(payload))
			r := httptest.NewRequest("POST", "/api/v1/auth/setup", nil)
			r.AddCookie(&http.Cookie{Name: setupCookieName, Value: payload + "." + hex.EncodeToString(mac.Sum(nil))})
			if h.setupAuthorized(r) != tc.want {
				t.Fatal("unexpected register authorization")
			}
		})
	}
	if h.setupAuthorized(httptest.NewRequest("POST", "/", nil)) {
		t.Fatal("missing cookie accepted")
	}
	h.setupSecret = ""
	r := httptest.NewRequest("POST", "/", nil)
	if h.setupAuthorized(r) {
		t.Fatal("missing secret accepted")
	}
}
