package auth

import (
	"bmsp-soar-middleware/internal/platform/response"
	"bmsp-soar-middleware/internal/platform/tenant"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"
)

func (h *Handler) allowedCustomer(w http.ResponseWriter, r *http.Request, actor User, id string, queries ...customerLookup) bool {
	if !uuid(id) {
		response.Error(w, 400, "invalid customer UUID")
		return false
	}
	if (!hasCustomer(actor, id) || id == tenant.BMSP) && !globalAdmin(actor) {
		response.Error(w, 403, "only BMSP Admin with Admin role can assign this customer")
		return false
	}
	var exists bool
	var query customerLookup = h.db
	if len(queries) > 0 {
		query = queries[0]
	}
	if err := query.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM bmsp_middleware_customers WHERE id=$1)`, id).Scan(&exists); err != nil {
		h.fail(w, err)
		return false
	}
	if !exists {
		response.Error(w, 400, "customer not found")
		return false
	}
	return true
}

func (h *Handler) Customers(w http.ResponseWriter, r *http.Request) {
	actor := current(r).User
	if r.Method == "GET" {
		ctx := r.Context()
		rows, err := h.db.QueryContext(ctx, `SELECT c.id,c.name,c.created_at,(SELECT count(*) FROM bmsp_middleware_users u WHERE u.customer_id=c.id OR EXISTS(SELECT 1 FROM bmsp_middleware_user_customers g WHERE g.user_id=u.id AND g.customer_id=c.id)) FROM bmsp_middleware_customers c WHERE `+tenant.Filter(ctx, "c.id")+` ORDER BY c.created_at,c.id`)
		if err != nil {
			h.fail(w, err)
			return
		}
		defer rows.Close()
		items := []map[string]any{}
		for rows.Next() {
			var id, name string
			var created any
			var members int
			if err = rows.Scan(&id, &name, &created, &members); err != nil {
				h.fail(w, err)
				return
			}
			items = append(items, map[string]any{"id": id, "name": name, "created_at": created, "members": members, "special": id == tenant.BMSP})
		}
		if err = rows.Err(); err != nil {
			h.fail(w, err)
			return
		}
		response.JSON(w, 200, items)
		return
	}
	if actor.Role != "admin" {
		response.Error(w, 403, "Admin role required")
		return
	}
	id := chi.URLParam(r, "id")
	if r.Method != "POST" && !uuid(id) {
		response.Error(w, 400, "invalid customer UUID")
		return
	}
	if (r.Method != "PATCH" || !hasCustomer(actor, id)) && actor.CustomerID != tenant.BMSP {
		response.Error(w, 403, "BMSP Admin membership required")
		return
	}
	if id == tenant.BMSP {
		response.Error(w, 403, "BMSP Admin group is protected")
		return
	}
	if r.Method == "DELETE" {
		if id == tenant.Default {
			response.Error(w, 409, "default customer is protected")
			return
		}
		result, err := h.db.ExecContext(r.Context(), `DELETE FROM bmsp_middleware_customers WHERE id=$1`, id)
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23503" {
			response.Error(w, 409, "customer still has users or resources")
			return
		}
		if err != nil {
			h.fail(w, err)
			return
		}
		n, _ := result.RowsAffected()
		if n == 0 {
			response.Error(w, 404, "customer not found")
			return
		}
		w.WriteHeader(204)
		return
	}
	var v struct {
		Name string `json:"name"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	defer r.Body.Close()
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(&v) != nil || d.Decode(new(any)) != io.EOF {
		response.Error(w, 400, "invalid customer JSON")
		return
	}
	v.Name = strings.TrimSpace(v.Name)
	if v.Name == "" || utf8.RuneCountInString(v.Name) > 120 {
		response.Error(w, 400, "customer name required (max 120 characters)")
		return
	}
	var row *sql.Row
	status := 200
	if r.Method == "POST" {
		row = h.db.QueryRowContext(r.Context(), `INSERT INTO bmsp_middleware_customers(name) VALUES($1) RETURNING id`, v.Name)
		status = 201
	} else {
		row = h.db.QueryRowContext(r.Context(), `UPDATE bmsp_middleware_customers SET name=$2 WHERE id=$1 RETURNING id`, id, v.Name)
	}
	err := row.Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		response.Error(w, 404, "customer not found")
		return
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		response.Error(w, 409, "customer name already exists")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	response.JSON(w, status, map[string]string{"id": id, "name": v.Name})
}
