package auth

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"slices"
	"sort"

	"bmsp-soar-middleware/internal/platform/response"
	"bmsp-soar-middleware/internal/platform/tenant"
)

const userAccessColumns = `COALESCE((SELECT json_agg(g.customer_id::text ORDER BY g.customer_id) FROM bmsp_middleware_user_customers g WHERE g.user_id=bmsp_middleware_users.id),'[]'::json)`

type customerLookup interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func accessIDs(u User) []string {
	ids := append([]string(nil), u.CustomerIDs...)
	if !slices.Contains(ids, u.CustomerID) {
		ids = append(ids, u.CustomerID)
	}
	return ids
}
func hasCustomer(u User, id string) bool {
	return u.CustomerID == tenant.BMSP || slices.Contains(accessIDs(u), id)
}
func globalAdmin(u User) bool { return u.CustomerID == tenant.BMSP && u.Role == "admin" }
func decodeAccess(u *User, data []byte) error {
	if err := json.Unmarshal(data, &u.CustomerIDs); err != nil {
		return err
	}
	u.CustomerIDs = accessIDs(*u)
	return nil
}
func loadUserAccess(ctx context.Context, tx *sql.Tx, u *User) error {
	var data []byte
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(json_agg(customer_id::text ORDER BY customer_id),'[]'::json) FROM bmsp_middleware_user_customers WHERE user_id=$1`, u.ID).Scan(&data); err != nil {
		return err
	}
	return decodeAccess(u, data)
}

// nil preserves existing grants; an explicit list replaces additional access.
// The primary customer is always included. Special membership remains primary-only.
func (h *Handler) requestedAccess(w http.ResponseWriter, r *http.Request, actor User, primary string, requested *[]string, previous User, query customerLookup) ([]string, bool) {
	ids := []string{}
	if requested != nil {
		ids = append(ids, (*requested)...)
	} else {
		for _, id := range previous.CustomerIDs {
			if id != previous.CustomerID {
				ids = append(ids, id)
			}
		}
	}
	ids = append(ids, primary)
	sort.Strings(ids)
	ids = slices.Compact(ids)
	if len(ids) > 100 {
		response.Error(w, 400, "at most 100 customer groups are allowed")
		return nil, false
	}
	for _, id := range ids {
		if !uuid(id) {
			response.Error(w, 400, "invalid customer UUID")
			return nil, false
		}
		if id == tenant.BMSP && primary != tenant.BMSP {
			response.Error(w, 403, "BMSP Admin must be assigned as the protected primary group")
			return nil, false
		}
	}
	old := accessIDs(previous)
	sort.Strings(old)
	if requested != nil && !slices.Equal(old, ids) && !globalAdmin(actor) {
		// Ordinary managers may create a user with only its primary group.
		if previous.ID != "" || len(ids) != 1 || ids[0] != primary {
			response.Error(w, 403, "only BMSP Admin with Admin role can change customer access")
			return nil, false
		}
	}
	if requested != nil && r.URL.Path == "/api/v1/auth/profile" && !slices.Equal(old, ids) {
		response.Error(w, 403, "customer access changes require User Management")
		return nil, false
	}
	var count int
	if err := query.QueryRowContext(r.Context(), `SELECT count(*) FROM bmsp_middleware_customers WHERE id=ANY($1::uuid[])`, ids).Scan(&count); err != nil {
		h.fail(w, err)
		return nil, false
	}
	if count != len(ids) {
		response.Error(w, 400, "customer not found")
		return nil, false
	}
	return ids, true
}
func saveUserAccess(ctx context.Context, tx *sql.Tx, id, primary string, ids []string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM bmsp_middleware_user_customers WHERE user_id=$1`, id); err != nil {
		return err
	}
	for _, customer := range ids {
		if customer == primary {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO bmsp_middleware_user_customers(user_id,customer_id) VALUES($1,$2)`, id, customer); err != nil {
			return err
		}
	}
	return nil
}
