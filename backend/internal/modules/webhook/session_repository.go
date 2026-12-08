package webhook

import (
	"bmsp-soar-middleware/internal/platform/tenant"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

var _ sessionStore = (*Repository)(nil)

const sessionColumns = "s.id,s.token_key,s.metadatas,s.created_at,COALESCE(p.expiration_mode,'unlimited'),p.expires_at,p.max_uses,COALESCE(p.use_count,0)"

func scanSession(row rowScanner) (WebhookSession, error) {
	var item WebhookSession
	err := row.Scan(&item.Session, &item.TokenKey, &item.Metadatas, &item.CreatedAt, &item.ExpirationMode, &item.ExpiresAt, &item.MaxUses, &item.UseCount)
	if err == nil {
		item.Status = item.state(time.Now())
	}
	return item, err
}
func (r *Repository) CreateSession(ctx context.Context, key string, metadata json.RawMessage, policies ...SessionPolicy) (WebhookSession, error) {
	policy := SessionPolicy{}
	if len(policies) > 0 {
		policy = policies[0]
	}
	policy, err := normalizeSessionPolicy(policy, time.Now())
	if err != nil {
		return WebhookSession{}, err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return WebhookSession{}, err
	}
	defer tx.Rollback()
	var item WebhookSession
	err = tx.QueryRowContext(ctx, `INSERT INTO bmsp_middleware_webhook_sessions(token_key,metadatas,customer_id) VALUES($1,$2::jsonb,$3) RETURNING id,token_key,metadatas,created_at`, key, string(metadata), tenant.ID(ctx)).Scan(&item.Session, &item.TokenKey, &item.Metadatas, &item.CreatedAt)
	if err != nil {
		return item, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO bmsp_middleware_session_limits(session_id,expiration_mode,expires_at,max_uses) VALUES($1,$2,$3,$4)`, item.Session, policy.ExpirationMode, policy.ExpiresAt, policy.MaxUses)
	if err != nil {
		return item, err
	}
	item.SessionPolicy = policy
	item.Status = "active"
	return item, tx.Commit()
}
func (r *Repository) ReserveSession(ctx context.Context, key, id string) (WebhookSession, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return WebhookSession{}, err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `INSERT INTO bmsp_middleware_session_limits(session_id) SELECT id FROM bmsp_middleware_webhook_sessions WHERE id=$1 AND token_key=$2 AND `+tenant.Filter(ctx, "customer_id")+` ON CONFLICT(session_id) DO NOTHING`, id, key)
	if err != nil {
		return WebhookSession{}, err
	}
	item, err := scanSession(tx.QueryRowContext(ctx, `SELECT `+sessionColumns+` FROM bmsp_middleware_webhook_sessions s JOIN bmsp_middleware_session_limits p ON p.session_id=s.id WHERE s.id=$1 AND s.token_key=$2 AND `+tenant.Filter(ctx, "s.customer_id")+` FOR UPDATE OF p`, id, key))
	if errors.Is(err, sql.ErrNoRows) {
		return item, ErrSessionNotFound
	}
	if err != nil {
		return item, err
	}
	if item.state(time.Now()) != "active" {
		return item, ErrSessionInactive
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM bmsp_middleware_session_reservations WHERE session_id=$1 AND expires_at<=clock_timestamp()`, id)
	if err != nil {
		return item, err
	}
	var pending int64
	if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM bmsp_middleware_session_reservations WHERE session_id=$1 AND expires_at>clock_timestamp()`, id).Scan(&pending); err != nil {
		return item, err
	}
	if item.MaxUses != nil && item.UseCount+pending >= *item.MaxUses {
		return item, ErrSessionBusy
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO bmsp_middleware_session_reservations(session_id,expires_at) VALUES($1,clock_timestamp()+INTERVAL '1 minute') RETURNING id`, id).Scan(&item.ReservationID)
	if err != nil {
		return item, err
	}
	return item, tx.Commit()
}

// Finalization is idempotent: deleting the reservation and increasing use_count
// share a transaction. Both reservation and finalization lock the policy first.
func (r *Repository) FinishSession(ctx context.Context, reservationID string, success bool) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var sessionID string
	err = tx.QueryRowContext(ctx, `SELECT session_id FROM bmsp_middleware_session_reservations WHERE id=$1`, reservationID).Scan(&sessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var lockedID string
	err = tx.QueryRowContext(ctx, `SELECT session_id FROM bmsp_middleware_session_limits WHERE session_id=$1 FOR UPDATE`, sessionID).Scan(&lockedID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM bmsp_middleware_session_reservations WHERE id=$1`, reservationID)
	if err != nil {
		return err
	}
	removed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if removed == 1 && success {
		if _, err = tx.ExecContext(ctx, `UPDATE bmsp_middleware_session_limits SET use_count=use_count+1 WHERE session_id=$1`, sessionID); err != nil {
			return err
		}
	}
	return tx.Commit()
}
func (r *Repository) GetSession(ctx context.Context, key, id string) (WebhookSession, error) {
	item, err := scanSession(r.db.QueryRowContext(ctx, `SELECT `+sessionColumns+` FROM bmsp_middleware_webhook_sessions s LEFT JOIN bmsp_middleware_session_limits p ON p.session_id=s.id WHERE s.id=$1 AND ($2='' OR s.token_key=$2) AND `+tenant.Filter(ctx, "s.customer_id"), id, key))
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrSessionNotFound
	}
	return item, err
}
func (r *Repository) ListSessions(ctx context.Context, key string) ([]WebhookSession, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+sessionColumns+` FROM bmsp_middleware_webhook_sessions s LEFT JOIN bmsp_middleware_session_limits p ON p.session_id=s.id WHERE ($1='' OR s.token_key=$1) AND `+tenant.Filter(ctx, "s.customer_id")+` ORDER BY s.created_at DESC,s.id DESC`, key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []WebhookSession{}
	for rows.Next() {
		item, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
func (r *Repository) DeleteSession(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM bmsp_middleware_webhook_sessions WHERE id=$1 AND `+tenant.Filter(ctx, "customer_id"), id)
	return deletedSession(res, err)
}

// Serialize edits with reservation/finalization and retain the lifetime usage
// counter. A live delivery must finish before its session can be changed.
func (r *Repository) UpdateSession(ctx context.Context, id string, metadata json.RawMessage, policy *SessionPolicy) (WebhookSession, error) {
	if metadata != nil && !validMetadata(metadata) {
		return WebhookSession{}, ErrInvalid
	}
	if policy != nil {
		value, err := normalizeSessionPolicy(*policy, time.Now())
		if err != nil {
			return WebhookSession{}, err
		}
		policy = &value
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return WebhookSession{}, err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `INSERT INTO bmsp_middleware_session_limits(session_id) SELECT id FROM bmsp_middleware_webhook_sessions WHERE id=$1 AND `+tenant.Filter(ctx, "customer_id")+` ON CONFLICT(session_id) DO NOTHING`, id)
	if err != nil {
		return WebhookSession{}, err
	}
	item, err := scanSession(tx.QueryRowContext(ctx, `SELECT `+sessionColumns+` FROM bmsp_middleware_webhook_sessions s JOIN bmsp_middleware_session_limits p ON p.session_id=s.id WHERE s.id=$1 AND `+tenant.Filter(ctx, "s.customer_id")+` FOR UPDATE OF p`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return item, ErrSessionNotFound
	}
	if err != nil {
		return item, err
	}
	var pending bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM bmsp_middleware_session_reservations WHERE session_id=$1 AND expires_at>clock_timestamp())`, id).Scan(&pending)
	if err != nil {
		return item, err
	}
	if pending {
		return item, ErrSessionBusy
	}
	if metadata != nil {
		_, err = tx.ExecContext(ctx, `UPDATE bmsp_middleware_webhook_sessions SET metadatas=$2::jsonb WHERE id=$1`, id, string(metadata))
		if err != nil {
			return item, err
		}
		item.Metadatas = metadata
	}
	if policy != nil {
		_, err = tx.ExecContext(ctx, `UPDATE bmsp_middleware_session_limits SET expiration_mode=$2,expires_at=$3,max_uses=$4 WHERE session_id=$1`, id, policy.ExpirationMode, policy.ExpiresAt, policy.MaxUses)
		if err != nil {
			return item, err
		}
		item.SessionPolicy = *policy
	}
	item.Status = item.state(time.Now())
	return item, tx.Commit()
}
func deletedSession(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return ErrSessionNotFound
	}
	return err
}
func (r *Repository) ListSessionTemplates(ctx context.Context) ([]SessionTemplate, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id,name,metadatas,created_at FROM bmsp_middleware_session_templates WHERE `+tenant.Filter(ctx, "customer_id")+` ORDER BY created_at DESC,id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []SessionTemplate{}
	for rows.Next() {
		var item SessionTemplate
		if err := rows.Scan(&item.ID, &item.Name, &item.Metadatas, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
func (r *Repository) SaveSessionTemplate(ctx context.Context, id, name string, metadata json.RawMessage) (SessionTemplate, error) {
	var item SessionTemplate
	var row *sql.Row
	if id == "" {
		row = r.db.QueryRowContext(ctx, `INSERT INTO bmsp_middleware_session_templates(token_key,name,metadatas,customer_id) VALUES('',$1,$2::jsonb,$3) RETURNING id,name,metadatas,created_at`, name, string(metadata), tenant.ID(ctx))
	} else {
		row = r.db.QueryRowContext(ctx, `UPDATE bmsp_middleware_session_templates SET name=$2,metadatas=$3::jsonb WHERE id=$1 AND `+tenant.Filter(ctx, "customer_id")+` RETURNING id,name,metadatas,created_at`, id, name, string(metadata))
	}
	err := row.Scan(&item.ID, &item.Name, &item.Metadatas, &item.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrSessionNotFound
	}
	return item, err
}
func (r *Repository) DeleteSessionTemplate(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM bmsp_middleware_session_templates WHERE id=$1 AND `+tenant.Filter(ctx, "customer_id"), id)
	return deletedSession(res, err)
}

func saveEndpointMetadata(ctx context.Context, tx *sql.Tx, endpointID, templateID string) (*SessionTemplate, error) {
	if templateID == "" {
		_, err := tx.ExecContext(ctx, `DELETE FROM bmsp_middleware_endpoint_metadata WHERE endpoint_id=$1`, endpointID)
		return nil, err
	}
	var item SessionTemplate
	err := tx.QueryRowContext(ctx, `SELECT id,name,metadatas,created_at FROM bmsp_middleware_session_templates WHERE id=$1 AND customer_id=(SELECT customer_id FROM bmsp_middleware_webhook_endpoints WHERE id=$2) AND `+tenant.Filter(ctx, "customer_id")+` FOR KEY SHARE`, templateID, endpointID).Scan(&item.ID, &item.Name, &item.Metadatas, &item.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInvalid
	}
	if err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO bmsp_middleware_endpoint_metadata(endpoint_id,template_id) VALUES($1,$2) ON CONFLICT(endpoint_id) DO UPDATE SET template_id=EXCLUDED.template_id`, endpointID, templateID)
	return &item, err
}
