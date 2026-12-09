package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"bmsp-soar-middleware/internal/platform/response"
	"bmsp-soar-middleware/internal/platform/tenant"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

const cookieName = "bmsp_session"
const userColumns = `id,email,name,role,created_at,customer_id,` + userAccessColumns

type User struct {
	CustomerIDs []string  `json:"customer_ids"`
	Manageable  *bool     `json:"can_manage,omitempty"`
	CustomerID  string    `json:"customer_id"`
	ID          string    `json:"id"`
	Email       string    `json:"email"`
	Name        string    `json:"name"`
	Role        string    `json:"role"`
	CreatedAt   time.Time `json:"created_at"`
}
type input struct {
	CustomerIDs     *[]string `json:"customer_ids"`
	CustomerID      string    `json:"customer_id"`
	Email           string    `json:"email"`
	Name            string    `json:"name"`
	Password        string    `json:"password"`
	CurrentPassword string    `json:"current_password"`
	Role            string    `json:"role"`
}
type contextKey struct{}
type identity struct {
	User    User
	Session string
}
type attempt struct {
	Count int
	Until time.Time
}
type Handler struct {
	db          *sql.DB
	origin      string
	secure      bool
	dummy       []byte
	mu          sync.Mutex
	attempts    map[string]attempt
	setupSecret string
}

func New(db *sql.DB, origin string, secure bool, setupSecret string) *Handler {
	dummy, _ := bcrypt.GenerateFromPassword([]byte("unused-dummy-password-for-timing"), 12)
	return &Handler{db: db, origin: strings.TrimRight(origin, "/"), secure: secure, dummy: dummy, attempts: map[string]attempt{}, setupSecret: setupSecret}
}
func Can(role, permission string) bool {
	switch permission {
	case "read":
		return role == "admin" || role == "developer" || role == "user" || role == "visitor"
	case "write", "test":
		return role == "admin" || role == "developer" || role == "user"
	case "delete", "users":
		return role == "admin" || role == "developer"
	}
	return false
}
func CanManage(actor User, target User) bool {
	for _, id := range accessIDs(target) {
		if !hasCustomer(actor, id) {
			return false
		}
	}
	if target.CustomerID == tenant.BMSP && (actor.CustomerID != tenant.BMSP || actor.Role != "admin") {
		return false
	}
	return actor.Role == "admin" || actor.Role == "developer" && target.Role != "admin"
}
func current(r *http.Request) identity {
	item, _ := r.Context().Value(contextKey{}).(identity)
	return item
}
func scan(row interface{ Scan(...any) error }) (User, error) {
	var u User
	var access []byte
	err := row.Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.CreatedAt, &u.CustomerID, &access)
	if err == nil {
		err = decodeAccess(&u, access)
	}
	return u, err
}
func hash(value string) string {
	result := sha256.Sum256([]byte(value))
	return hex.EncodeToString(result[:])
}
func (h *Handler) Safety(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			response.Error(w, 401, "login required")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		scheme := "http"
		if h.secure || r.TLS != nil {
			scheme = "https"
		}
		if origin := r.Header.Get("Origin"); origin != "" && origin != h.origin && origin != scheme+"://"+r.Host {
			response.Error(w, 403, "origin not permitted")
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" && r.Header.Get("X-CSRF-Protection") != "1" {
			response.Error(w, 403, "CSRF protection header required")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
func (h *Handler) Require(permission string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if h == nil {
				response.Error(w, 401, "login required")
				return
			}
			cookie, err := r.Cookie(cookieName)
			if err != nil || len(cookie.Value) != 43 {
				response.Error(w, 401, "login required")
				return
			}
			key := hash(cookie.Value)
			u, err := scan(h.db.QueryRowContext(r.Context(), `SELECT u.id,u.email,u.name,u.role,u.created_at,u.customer_id,`+strings.ReplaceAll(userAccessColumns, "bmsp_middleware_users.id", "u.id")+` FROM bmsp_middleware_sessions s JOIN bmsp_middleware_users u ON u.id=s.user_id WHERE s.token_hash=$1 AND s.expires_at>NOW()`, key))
			if errors.Is(err, sql.ErrNoRows) {
				response.Error(w, 401, "session expired; please login")
				return
			}
			if err != nil {
				response.Error(w, 503, "authentication database unavailable")
				return
			}
			if !Can(u.Role, permission) {
				response.Error(w, 403, "permission denied")
				return
			}
			ctx := tenant.WithAccess(r.Context(), u.CustomerID, accessIDs(u), u.CustomerID == tenant.BMSP)
			if selected := r.Header.Get("X-Customer-ID"); selected != "" && !strings.HasPrefix(r.URL.Path, "/api/v1/auth/") {
				if !hasCustomer(u, selected) {
					response.Error(w, 403, "customer access denied")
					return
				}
				if !uuid(selected) {
					response.Error(w, 400, "invalid customer UUID")
					return
				}
				var exists bool
				if err := h.db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM bmsp_middleware_customers WHERE id=$1)`, selected).Scan(&exists); err != nil {
					h.fail(w, err)
					return
				}
				if !exists {
					response.Error(w, 400, "customer not found")
					return
				}
				ctx = tenant.With(r.Context(), selected, false)
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(ctx, contextKey{}, identity{u, key})))
		})
	}
}

// Browser tester requests carry the login cookie and must honor customer scope.
// External integrations continue to authenticate with their webhook token.
func (h *Handler) WebhookAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := r.Cookie(cookieName); err == nil {
			h.Safety(h.Require("test")(next)).ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func decode(w http.ResponseWriter, r *http.Request) (input, bool) {
	var v input
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	defer r.Body.Close()
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(&v) != nil || d.Decode(new(any)) != io.EOF {
		response.Error(w, 400, "invalid account JSON")
		return v, false
	}
	v.Email = strings.ToLower(strings.TrimSpace(v.Email))
	v.Name = strings.TrimSpace(v.Name)
	return v, true
}
func validProfile(v input) bool {
	address, err := mail.ParseAddress(v.Email)
	return err == nil && address.Address == v.Email && len(v.Email) <= 254 && v.Name != "" && utf8.RuneCountInString(v.Name) <= 120
}
func validPassword(p string) bool { return utf8.RuneCountInString(p) >= 12 && len(p) <= 72 }
func validRole(role string) bool {
	return role == "admin" || role == "developer" || role == "user" || role == "visitor"
}
func (h *Handler) fail(w http.ResponseWriter, err error) {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		response.Error(w, 409, "email already exists")
		return
	}
	response.Error(w, 503, "account database unavailable")
}
func (h *Handler) limited(w http.ResponseWriter, r *http.Request) bool {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	for key, a := range h.attempts {
		if now.After(a.Until) {
			delete(h.attempts, key)
		}
	}
	a := h.attempts[ip]
	if a.Count >= 10 || len(h.attempts) > 4096 {
		w.Header().Set("Retry-After", "60")
		response.Error(w, 429, "too many login attempts; try again in a minute")
		return true
	}
	if a.Count == 0 {
		a.Until = now.Add(time.Minute)
	}
	a.Count++
	h.attempts[ip] = a
	return false
}
func session(ctx context.Context, tx *sql.Tx, id string) (string, error) {
	data := make([]byte, 32)
	if _, err := rand.Read(data); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(data)
	_, err := tx.ExecContext(ctx, `DELETE FROM bmsp_middleware_sessions WHERE expires_at<=NOW()`)
	if err != nil {
		return "", err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO bmsp_middleware_sessions(token_hash,user_id,expires_at) VALUES($1,$2,NOW()+INTERVAL '7 days')`, hash(token), id)
	return token, err
}
func (h *Handler) cookie(w http.ResponseWriter, token string) {
	age := 7 * 24 * 60 * 60
	if token == "" {
		age = -1
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", MaxAge: age, HttpOnly: true, Secure: h.secure, SameSite: http.SameSiteLaxMode})
}
func (h *Handler) Status(w http.ResponseWriter, r *http.Request) {
	var count int
	if err := h.db.QueryRowContext(r.Context(), `SELECT count(*) FROM bmsp_middleware_users`).Scan(&count); err != nil {
		h.fail(w, err)
		return
	}
	response.JSON(w, 200, map[string]bool{"setup_required": count == 0, "setup_authorized": count == 0 && h.setupAuthorized(r)})
}

const setupCookieName = "bmsp_register"

func (h *Handler) setupAuthorized(r *http.Request) bool {
	if len(h.setupSecret) < 32 {
		return false
	}
	cookie, err := r.Cookie(setupCookieName)
	if err != nil {
		return false
	}
	parts := strings.Split(cookie.Value, ".")
	if len(parts) != 3 || len(parts[1]) != 32 {
		return false
	}
	expires, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || expires <= time.Now().Unix() || expires > time.Now().Add(5*time.Minute).Unix() {
		return false
	}
	signature, err := hex.DecodeString(parts[2])
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(h.setupSecret))
	mac.Write([]byte(parts[0] + "." + parts[1]))
	return hmac.Equal(signature, mac.Sum(nil))
}
func (h *Handler) setupCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: setupCookieName, Value: value, Path: "/api/v1/auth", MaxAge: maxAge, HttpOnly: true, Secure: h.secure, SameSite: http.SameSiteLaxMode})
}
func (h *Handler) VerifySetup(w http.ResponseWriter, r *http.Request) {
	if h.limited(w, r) {
		return
	}
	if len(h.setupSecret) < 32 {
		response.Error(w, 503, "SETUP_SECRET is not configured")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	defer r.Body.Close()
	var v struct {
		Secret string `json:"secret"`
	}
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(&v) != nil || d.Decode(new(any)) != io.EOF {
		response.Error(w, 400, "invalid secret request")
		return
	}
	expected, actual := sha256.Sum256([]byte(h.setupSecret)), sha256.Sum256([]byte(v.Secret))
	if !hmac.Equal(expected[:], actual[:]) {
		response.Error(w, 403, "SECRET ไม่ถูกต้อง")
		return
	}
	var count int
	if err := h.db.QueryRowContext(r.Context(), `SELECT count(*) FROM bmsp_middleware_users`).Scan(&count); err != nil {
		h.fail(w, err)
		return
	}
	if count != 0 {
		response.Error(w, 409, "registration is closed")
		return
	}
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		h.fail(w, err)
		return
	}
	payload := strconv.FormatInt(time.Now().Add(5*time.Minute).Unix(), 10) + "." + hex.EncodeToString(nonce)
	mac := hmac.New(sha256.New, []byte(h.setupSecret))
	mac.Write([]byte(payload))
	h.setupCookie(w, payload+"."+hex.EncodeToString(mac.Sum(nil)), 300)
	response.JSON(w, 200, map[string]bool{"setup_authorized": true})
}
func (h *Handler) Setup(w http.ResponseWriter, r *http.Request) {
	if h.limited(w, r) {
		return
	}
	if !h.setupAuthorized(r) {
		response.Error(w, 403, "verify SECRET before registration")
		return
	}
	v, ok := decode(w, r)
	if !ok {
		return
	}
	if !validProfile(v) || !validPassword(v.Password) || v.Role != "" || v.CustomerID != "" || v.CustomerIDs != nil {
		response.Error(w, 400, "valid name/email and password of 12 characters (max 72 bytes) required")
		return
	}
	password, err := bcrypt.GenerateFromPassword([]byte(v.Password), 12)
	if err != nil {
		h.fail(w, err)
		return
	}
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(r.Context(), `SELECT pg_advisory_xact_lock(732164093)`); err != nil {
		h.fail(w, err)
		return
	}
	var count int
	if err = tx.QueryRowContext(r.Context(), `SELECT count(*) FROM bmsp_middleware_users`).Scan(&count); err != nil {
		h.fail(w, err)
		return
	}
	if count != 0 {
		response.Error(w, 409, "initial admin already exists")
		return
	}
	u, err := scan(tx.QueryRowContext(r.Context(), `INSERT INTO bmsp_middleware_users(email,name,password_hash,role,customer_id) VALUES($1,$2,$3,'admin',$4) RETURNING `+userColumns, v.Email, v.Name, string(password), tenant.BMSP))
	if err != nil {
		h.fail(w, err)
		return
	}
	token, err := session(r.Context(), tx, u.ID)
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	h.cookie(w, token)
	h.setupCookie(w, "", -1)
	response.JSON(w, 201, u)
}
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	if h.limited(w, r) {
		return
	}
	v, ok := decode(w, r)
	if !ok {
		return
	}
	if len(v.Password) > 72 {
		response.Error(w, 401, "invalid email or password")
		return
	}
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	var u User
	var password string
	err = tx.QueryRowContext(r.Context(), `SELECT id,email,name,role,created_at,customer_id,password_hash FROM bmsp_middleware_users WHERE email=$1 FOR SHARE`, v.Email).Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.CreatedAt, &u.CustomerID, &password)
	if errors.Is(err, sql.ErrNoRows) {
		bcrypt.CompareHashAndPassword(h.dummy, []byte(v.Password))
		response.Error(w, 401, "invalid email or password")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(password), []byte(v.Password)) != nil {
		response.Error(w, 401, "invalid email or password")
		return
	}
	if err = loadUserAccess(r.Context(), tx, &u); err != nil {
		h.fail(w, err)
		return
	}
	// Replace any existing session represented by this browser's cookie.
	if old, e := r.Cookie(cookieName); e == nil {
		if _, err = tx.ExecContext(r.Context(), `DELETE FROM bmsp_middleware_sessions WHERE token_hash=$1`, hash(old.Value)); err != nil {
			h.fail(w, err)
			return
		}
	}
	token, err := session(r.Context(), tx, u.ID)
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	h.cookie(w, token)
	response.JSON(w, 200, u)
}
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) { response.JSON(w, 200, current(r).User) }
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if _, err := h.db.ExecContext(r.Context(), `DELETE FROM bmsp_middleware_sessions WHERE token_hash=$1`, current(r).Session); err != nil {
		h.fail(w, err)
		return
	}
	h.cookie(w, "")
	w.WriteHeader(204)
}
func (h *Handler) Users(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.QueryContext(r.Context(), `SELECT `+userColumns+` FROM bmsp_middleware_users WHERE (`+tenant.Filter(r.Context(), "customer_id")+` OR EXISTS(SELECT 1 FROM bmsp_middleware_user_customers visible WHERE visible.user_id=bmsp_middleware_users.id AND `+tenant.Filter(r.Context(), "visible.customer_id")+`)) ORDER BY created_at DESC,id`)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer rows.Close()
	users := []User{}
	for rows.Next() {
		u, err := scan(rows)
		if err != nil {
			h.fail(w, err)
			return
		}
		manageable := CanManage(current(r).User, u)
		u.Manageable = &manageable
		// List only grant IDs visible to this actor; management checks use the full set.
		visible := []string{}
		for _, id := range u.CustomerIDs {
			if hasCustomer(current(r).User, id) {
				visible = append(visible, id)
			}
		}
		u.CustomerIDs = visible
		users = append(users, u)
	}
	if err = rows.Err(); err != nil {
		h.fail(w, err)
		return
	}
	response.JSON(w, 200, users)
}
func (h *Handler) CreateUser(w http.ResponseWriter, r *http.Request) {
	actor := current(r).User
	v, ok := decode(w, r)
	if !ok {
		return
	}
	if v.Role == "" {
		v.Role = "user"
	}
	if v.CustomerID == "" {
		v.CustomerID = tenant.ID(r.Context())
		if v.CustomerID == tenant.BMSP {
			v.CustomerID = tenant.Default
		}
	}
	if !h.allowedCustomer(w, r, actor, v.CustomerID) {
		return
	}
	if actor.Role != "admin" && v.Role != "user" {
		response.Error(w, 403, "only Admin can assign roles")
		return
	}
	if !validProfile(v) || !validRole(v.Role) || !validPassword(v.Password) {
		response.Error(w, 400, "valid name/email, role and password of 12 characters (max 72 bytes) required")
		return
	}
	access, ok := h.requestedAccess(w, r, actor, v.CustomerID, v.CustomerIDs, User{CustomerID: v.CustomerID}, h.db)
	if !ok {
		return
	}
	password, err := bcrypt.GenerateFromPassword([]byte(v.Password), 12)
	if err != nil {
		h.fail(w, err)
		return
	}
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	u, err := scan(tx.QueryRowContext(r.Context(), `INSERT INTO bmsp_middleware_users(email,name,password_hash,role,customer_id) VALUES($1,$2,$3,$4,$5) RETURNING `+userColumns, v.Email, v.Name, string(password), v.Role, v.CustomerID))
	if err != nil {
		h.fail(w, err)
		return
	}
	if err = saveUserAccess(r.Context(), tx, u.ID, u.CustomerID, access); err == nil {
		err = tx.Commit()
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	u.CustomerIDs = access
	response.JSON(w, 201, u)
}
func (h *Handler) UpdateUser(w http.ResponseWriter, r *http.Request) { h.update(w, r, false) }
func (h *Handler) Profile(w http.ResponseWriter, r *http.Request)    { h.update(w, r, true) }
func (h *Handler) update(w http.ResponseWriter, r *http.Request, self bool) {
	actor := current(r).User
	id := strings.ToLower(chi.URLParam(r, "id"))
	if self {
		id = actor.ID
	}
	if !uuid(id) {
		response.Error(w, 400, "invalid user UUID")
		return
	}
	v, ok := decode(w, r)
	if !ok {
		return
	}
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(r.Context(), `SELECT pg_advisory_xact_lock(732164093)`); err != nil {
		h.fail(w, err)
		return
	}
	var target User
	var oldPassword string
	err = tx.QueryRowContext(r.Context(), `SELECT id,email,name,role,created_at,customer_id,password_hash FROM bmsp_middleware_users WHERE id=$1 FOR UPDATE`, id).Scan(&target.ID, &target.Email, &target.Name, &target.Role, &target.CreatedAt, &target.CustomerID, &oldPassword)
	if errors.Is(err, sql.ErrNoRows) {
		response.Error(w, 404, "user not found")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	if err = loadUserAccess(r.Context(), tx, &target); err != nil {
		h.fail(w, err)
		return
	}
	if !self && !CanManage(actor, target) {
		response.Error(w, 403, "Developer cannot modify Admin accounts")
		return
	}
	if v.CustomerID == "" {
		v.CustomerID = target.CustomerID
	}
	if v.CustomerID != target.CustomerID {
		if self || actor.CustomerID != tenant.BMSP || actor.Role != "admin" {
			response.Error(w, 403, "only BMSP Admin with Admin role can transfer users")
			return
		}
		if !h.allowedCustomer(w, r, actor, v.CustomerID, tx) {
			return
		}
	}
	access, ok := h.requestedAccess(w, r, actor, v.CustomerID, v.CustomerIDs, target, tx)
	if !ok {
		return
	}
	if v.Role == "" {
		v.Role = target.Role
	}
	if (self || actor.Role != "admin") && v.Role != target.Role {
		response.Error(w, 403, "role change is not permitted")
		return
	}
	if self {
		if v.Email != "" && v.Email != target.Email {
			response.Error(w, 403, "email changes require User Management")
			return
		}
		v.Email = target.Email
	}
	if !validProfile(v) || !validRole(v.Role) || (v.Password != "" && !validPassword(v.Password)) {
		response.Error(w, 400, "invalid name/email/role or password (12 characters, max 72 bytes)")
		return
	}
	if self && v.Password != "" && bcrypt.CompareHashAndPassword([]byte(oldPassword), []byte(v.CurrentPassword)) != nil {
		response.Error(w, 403, "current password is incorrect")
		return
	}
	if target.CustomerID == tenant.BMSP && target.Role == "admin" && (v.Role != "admin" || v.CustomerID != tenant.BMSP) {
		var count int
		if err = tx.QueryRowContext(r.Context(), `SELECT count(*) FROM bmsp_middleware_users WHERE role='admin' AND customer_id=$1`, tenant.BMSP).Scan(&count); err != nil {
			h.fail(w, err)
			return
		}
		if count <= 1 {
			response.Error(w, 409, "cannot remove the last Admin role")
			return
		}
	}
	password := oldPassword
	if v.Password != "" {
		encoded, e := bcrypt.GenerateFromPassword([]byte(v.Password), 12)
		if e != nil {
			h.fail(w, e)
			return
		}
		password = string(encoded)
	}
	u, err := scan(tx.QueryRowContext(r.Context(), `UPDATE bmsp_middleware_users SET email=$1,name=$2,role=$3,password_hash=$4,customer_id=$6 WHERE id=$5 RETURNING `+userColumns, v.Email, v.Name, v.Role, password, id, v.CustomerID))
	if err != nil {
		h.fail(w, err)
		return
	}
	if err = saveUserAccess(r.Context(), tx, u.ID, u.CustomerID, access); err != nil {
		h.fail(w, err)
		return
	}
	u.CustomerIDs = access
	token := ""
	rotateSelf := v.Password != "" && target.ID == actor.ID
	if v.Password != "" {
		if _, err = tx.ExecContext(r.Context(), `DELETE FROM bmsp_middleware_sessions WHERE user_id=$1`, id); err != nil {
			h.fail(w, err)
			return
		}
		if rotateSelf {
			token, err = session(r.Context(), tx, id)
			if err != nil {
				h.fail(w, err)
				return
			}
		}
	}
	if err = tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	if rotateSelf {
		h.cookie(w, token)
	}
	response.JSON(w, 200, u)
}
func (h *Handler) DeleteUser(w http.ResponseWriter, r *http.Request) {
	actor := current(r).User
	id := strings.ToLower(chi.URLParam(r, "id"))
	if !uuid(id) {
		response.Error(w, 400, "invalid user UUID")
		return
	}
	if id == actor.ID {
		response.Error(w, 409, "cannot delete your own account")
		return
	}
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(r.Context(), `SELECT pg_advisory_xact_lock(732164093)`); err != nil {
		h.fail(w, err)
		return
	}
	target, err := scan(tx.QueryRowContext(r.Context(), `SELECT `+userColumns+` FROM bmsp_middleware_users WHERE id=$1 FOR UPDATE`, id))
	if errors.Is(err, sql.ErrNoRows) {
		response.Error(w, 404, "user not found")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	if !CanManage(actor, target) {
		response.Error(w, 403, "Developer cannot delete Admin accounts")
		return
	}
	if target.Role == "admin" && target.CustomerID == tenant.BMSP {
		var count int
		if err = tx.QueryRowContext(r.Context(), `SELECT count(*) FROM bmsp_middleware_users WHERE role='admin' AND customer_id=$1`, tenant.BMSP).Scan(&count); err != nil {
			h.fail(w, err)
			return
		}
		if count <= 1 {
			response.Error(w, 409, "cannot delete the last Admin")
			return
		}
	}
	if _, err = tx.ExecContext(r.Context(), `DELETE FROM bmsp_middleware_users WHERE id=$1`, id); err == nil {
		err = tx.Commit()
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(204)
}
func uuid(id string) bool {
	if len(id) != 36 || id[8] != '-' || id[13] != '-' || id[18] != '-' || id[23] != '-' {
		return false
	}
	_, err := hex.DecodeString(strings.ReplaceAll(id, "-", ""))
	return err == nil
}
