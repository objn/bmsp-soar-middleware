package webhook

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

var _ sessionStore = (*Repository)(nil)

func (r *Repository) CreateSession(ctx context.Context, key string, metadata json.RawMessage) (WebhookSession, error) {
	var item WebhookSession
	err := r.db.QueryRowContext(ctx, `INSERT INTO bmsp_middleware_webhook_sessions(token_key,metadatas) VALUES($1,$2::jsonb) RETURNING id,token_key,metadatas,created_at`, key, string(metadata)).Scan(&item.Session, &item.TokenKey, &item.Metadatas, &item.CreatedAt)
	return item, err
}
func (r *Repository) GetSession(ctx context.Context, key, id string) (WebhookSession, error) {
	var item WebhookSession
	err := r.db.QueryRowContext(ctx, `SELECT id,token_key,metadatas,created_at FROM bmsp_middleware_webhook_sessions WHERE id=$1 AND ($2='' OR token_key=$2)`, id, key).Scan(&item.Session, &item.TokenKey, &item.Metadatas, &item.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrSessionNotFound
	}
	return item, err
}
func (r *Repository) ListSessions(ctx context.Context, key string) ([]WebhookSession, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id,token_key,metadatas,created_at FROM bmsp_middleware_webhook_sessions WHERE ($1='' OR token_key=$1) ORDER BY created_at DESC,id DESC`, key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []WebhookSession{}
	for rows.Next() {
		var item WebhookSession
		if err := rows.Scan(&item.Session, &item.TokenKey, &item.Metadatas, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
func (r *Repository) DeleteSession(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM bmsp_middleware_webhook_sessions WHERE id=$1`, id)
	return deletedSession(res, err)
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
func (r *Repository) ListSessionTemplates(ctx context.Context, key string) ([]SessionTemplate, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id,token_key,name,metadatas,created_at FROM bmsp_middleware_session_templates WHERE ($1='' OR token_key=$1) ORDER BY created_at DESC,id DESC`, key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []SessionTemplate{}
	for rows.Next() {
		var item SessionTemplate
		if err := rows.Scan(&item.ID, &item.TokenKey, &item.Name, &item.Metadatas, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
func (r *Repository) SaveSessionTemplate(ctx context.Context, id, key, name string, metadata json.RawMessage) (SessionTemplate, error) {
	var item SessionTemplate
	var row *sql.Row
	if id == "" {
		row = r.db.QueryRowContext(ctx, `INSERT INTO bmsp_middleware_session_templates(token_key,name,metadatas) VALUES($1,$2,$3::jsonb) RETURNING id,token_key,name,metadatas,created_at`, key, name, string(metadata))
	} else {
		row = r.db.QueryRowContext(ctx, `UPDATE bmsp_middleware_session_templates SET token_key=$2,name=$3,metadatas=$4::jsonb WHERE id=$1 RETURNING id,token_key,name,metadatas,created_at`, id, key, name, string(metadata))
	}
	err := row.Scan(&item.ID, &item.TokenKey, &item.Name, &item.Metadatas, &item.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrSessionNotFound
	}
	return item, err
}
func (r *Repository) DeleteSessionTemplate(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM bmsp_middleware_session_templates WHERE id=$1`, id)
	return deletedSession(res, err)
}
