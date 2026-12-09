package auth

import (
	"bmsp-soar-middleware/internal/platform/response"
	"bmsp-soar-middleware/internal/platform/tenant"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

const maxFileBytes = 1 << 20

func newFileToken() (string, error) {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return "", err
	}
	return hash(hex.EncodeToString(secret)), nil
}
func (h *Handler) GenerateRawFileToken(w http.ResponseWriter, r *http.Request) {
	token, err := newFileToken()
	if err != nil {
		h.fileError(w, err)
		return
	}
	response.JSON(w, 200, map[string]string{"token": token})
}

type rawFile struct {
	ID         string    `json:"id"`
	CustomerID string    `json:"customer_id"`
	Name       string    `json:"name"`
	Token      string    `json:"token"`
	Content    string    `json:"content"`
	Size       int       `json:"size"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

const fileColumns = `id,customer_id,name,token,content,octet_length(content),created_at,updated_at`

func scanFile(row interface{ Scan(...any) error }) (rawFile, error) {
	var f rawFile
	err := row.Scan(&f.ID, &f.CustomerID, &f.Name, &f.Token, &f.Content, &f.Size, &f.CreatedAt, &f.UpdatedAt)
	return f, err
}
func validFilename(name string) bool {
	return name != "" && name != "." && name != ".." && len(name) <= 255 && !strings.ContainsAny(name, "/\\\r\n\x00") && strings.TrimSpace(name) == name
}
func (h *Handler) fileError(w http.ResponseWriter, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		response.Error(w, 404, "file not found")
		return
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		if pg.Code == "23505" {
			response.Error(w, 409, "filename already exists in this customer")
			return
		}
		if pg.Code == "23514" {
			response.Error(w, 413, "file exceeds 1 MiB")
			return
		}
	}
	response.Error(w, 503, "raw file database unavailable")
}
func (h *Handler) RawFiles(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id := chi.URLParam(r, "id")
	scope := tenant.Filter(r.Context(), "customer_id")
	if id != "" && !uuid(id) {
		response.Error(w, 400, "invalid file UUID")
		return
	}
	if r.Method == "GET" && id == "" {
		rows, err := h.db.QueryContext(r.Context(), `SELECT id,customer_id,name,token,'' AS content,octet_length(content),created_at,updated_at FROM bmsp_middleware_raw_files WHERE `+scope+` ORDER BY updated_at DESC,id`)
		if err != nil {
			h.fileError(w, err)
			return
		}
		defer rows.Close()
		files := []rawFile{}
		for rows.Next() {
			f, err := scanFile(rows)
			if err != nil {
				h.fileError(w, err)
				return
			}
			files = append(files, f)
		}
		if err = rows.Err(); err != nil {
			h.fileError(w, err)
			return
		}
		response.JSON(w, 200, files)
		return
	}
	if r.Method == "GET" {
		f, err := scanFile(h.db.QueryRowContext(r.Context(), `SELECT `+fileColumns+` FROM bmsp_middleware_raw_files WHERE id=$1 AND `+scope, id))
		if err != nil {
			h.fileError(w, err)
			return
		}
		response.JSON(w, 200, f)
		return
	}
	if r.Method == "DELETE" {
		result, err := h.db.ExecContext(r.Context(), `DELETE FROM bmsp_middleware_raw_files WHERE id=$1 AND `+scope, id)
		if err != nil {
			h.fileError(w, err)
			return
		}
		n, _ := result.RowsAffected()
		if n == 0 {
			h.fileError(w, sql.ErrNoRows)
			return
		}
		w.WriteHeader(204)
		return
	}
	var v struct {
		Name    string  `json:"name"`
		Content *string `json:"content"`
		Token   string  `json:"token"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 6*maxFileBytes+4096)
	defer r.Body.Close()
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(&v) != nil || d.Decode(new(any)) != io.EOF || v.Content == nil || len(*v.Content) > maxFileBytes || strings.ContainsRune(*v.Content, 0) || (v.Name != "" && !validFilename(v.Name)) {
		response.Error(w, 400, "valid filename and content of at most 1 MiB required")
		return
	}
	if v.Token != "" {
		decoded, err := hex.DecodeString(v.Token)
		if id != "" || err != nil || len(decoded) != 32 || strings.ToLower(v.Token) != v.Token {
			response.Error(w, 400, "token must be a lowercase SHA-256 hex value and is only accepted when creating a file")
			return
		}
	}
	var row *sql.Row
	status := 200
	if id == "" {
		if !validFilename(v.Name) {
			response.Error(w, 400, "filename required")
			return
		}
		if v.Token == "" {
			var err error
			v.Token, err = newFileToken()
			if err != nil {
				h.fileError(w, err)
				return
			}
		}
		row = h.db.QueryRowContext(r.Context(), `INSERT INTO bmsp_middleware_raw_files(customer_id,name,token,content) VALUES($1,$2,$3,$4) RETURNING `+fileColumns, tenant.ID(r.Context()), v.Name, v.Token, *v.Content)
		status = 201
	} else {
		expression := "$3"
		if r.Method == "PATCH" {
			expression = "content || $3"
		}
		row = h.db.QueryRowContext(r.Context(), `UPDATE bmsp_middleware_raw_files SET name=CASE WHEN $2='' THEN name ELSE $2 END,content=`+expression+`,updated_at=NOW() WHERE id=$1 AND `+scope+` RETURNING `+fileColumns, id, v.Name, *v.Content)
	}
	f, err := scanFile(row)
	if err != nil {
		var pg *pgconn.PgError
		if id == "" && errors.As(err, &pg) && pg.Code == "23505" {
			// Return only the conflicting file in the write customer. A global
			// list may contain identical filenames belonging to other customers.
			existing, lookupErr := scanFile(h.db.QueryRowContext(r.Context(), `SELECT id,customer_id,name,token,'' AS content,octet_length(content),created_at,updated_at FROM bmsp_middleware_raw_files WHERE customer_id=$1 AND name=$2`, tenant.ID(r.Context()), v.Name))
			if lookupErr == nil {
				response.JSON(w, 409, map[string]any{"error": "filename already exists in this customer", "existing_file": existing})
				return
			}
			response.Error(w, 409, "file token already in use; generate a new token")
			return
		}
		h.fileError(w, err)
		return
	}
	response.JSON(w, status, f)
}

// ExternalRawFile requires an authenticated identity, role permission, permitted
// customer scope, and an exact filename / per-file hash pair.
func (h *Handler) ExternalRawFile(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if h == nil {
		response.Error(w, 503, "raw files unavailable")
		return
	}
	actor := current(r).User
	if actor.ID == "" {
		response.Error(w, 401, "login required")
		return
	}
	permission := "read"
	if r.Method != http.MethodGet {
		permission = "write"
	}
	if !Can(actor.Role, permission) {
		response.Error(w, 403, "permission denied")
		return
	}
	if _, ok := tenant.Current(r.Context()); !ok {
		response.Error(w, 401, "authenticated customer scope required")
		return
	}
	name := chi.URLParam(r, "name")
	token := r.Header.Get("auth")
	data, err := hex.DecodeString(token)
	if err != nil || len(data) != 32 || !validFilename(name) {
		response.Error(w, 401, "valid auth header and exact filename required")
		return
	}
	var customerID string
	err = h.db.QueryRowContext(r.Context(), `SELECT customer_id FROM bmsp_middleware_raw_files WHERE name=$1 AND token=$2`, name, token).Scan(&customerID)
	if errors.Is(err, sql.ErrNoRows) {
		response.Error(w, 401, "invalid file credential or filename")
		return
	}
	if err != nil {
		h.fileError(w, err)
		return
	}
	if !tenant.Allows(r.Context(), customerID) {
		response.Error(w, 403, "customer access denied")
		return
	}
	scope := tenant.Filter(r.Context(), "customer_id")
	if r.Method == "GET" {
		var content string
		err = h.db.QueryRowContext(r.Context(), `SELECT content FROM bmsp_middleware_raw_files WHERE name=$1 AND token=$2 AND `+scope, name, token).Scan(&content)
		if errors.Is(err, sql.ErrNoRows) {
			response.Error(w, 401, "invalid file credential or filename")
			return
		}
		if err != nil {
			h.fileError(w, err)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, content)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxFileBytes)
	defer r.Body.Close()
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var size *http.MaxBytesError
		if errors.As(err, &size) {
			response.Error(w, 413, "file exceeds 1 MiB")
		} else {
			response.Error(w, 400, "could not read file body")
		}
		return
	}
	if !utf8.Valid(body) || strings.ContainsRune(string(body), 0) {
		response.Error(w, 400, "UTF-8 text content required")
		return
	}
	expression := "$3"
	if r.Method == "PATCH" {
		expression = "content || $3"
	}
	result, err := h.db.ExecContext(r.Context(), `UPDATE bmsp_middleware_raw_files SET content=`+expression+`,updated_at=NOW() WHERE name=$1 AND token=$2 AND `+scope, name, token, string(body))
	if err != nil {
		h.fileError(w, err)
		return
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		response.Error(w, 401, "invalid file credential or filename")
		return
	}
	w.WriteHeader(204)
}
