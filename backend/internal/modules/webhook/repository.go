package webhook

import (
	"bmsp-soar-middleware/internal/platform/tenant"
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db} }

const endpointColumns = `id, name, description, destination_url, destination_method, body_mode, body_template, conditions, created_at, capture_only, COALESCE(NULLIF(token_value,''),btrim(token_hash::text)) AS token, COALESCE((SELECT source FROM bmsp_middleware_webhook_templates WHERE endpoint_id=bmsp_middleware_webhook_endpoints.id),'') AS body_template_source, btrim(token_hash::text) AS token_identity, (SELECT json_build_object('id',t.id,'name',t.name,'metadatas',t.metadatas,'created_at',t.created_at) FROM bmsp_middleware_endpoint_metadata m JOIN bmsp_middleware_session_templates t ON t.id=m.template_id WHERE m.endpoint_id=bmsp_middleware_webhook_endpoints.id) AS metadata_template, (SELECT rules FROM bmsp_middleware_endpoint_rules WHERE endpoint_id=bmsp_middleware_webhook_endpoints.id) AS rules, customer_id`

type rowScanner interface{ Scan(...any) error }

func scanEndpoint(row rowScanner) (Endpoint, error) {
	var item Endpoint
	var template, conditions, metadataTemplate, ruleData []byte
	var tokenIdentity string
	err := row.Scan(&item.ID, &item.Name, &item.Description, &item.DestinationURL, &item.DestinationMethod, &item.BodyMode, &template, &conditions, &item.CreatedAt, &item.CaptureOnly, &item.Token, &item.BodyTemplateSource, &tokenIdentity, &metadataTemplate, &ruleData, &item.CustomerID)
	if err != nil {
		return Endpoint{}, err
	}
	if len(metadataTemplate) > 0 {
		if err := json.Unmarshal(metadataTemplate, &item.MetadataTemplate); err != nil {
			return Endpoint{}, err
		}
		if item.MetadataTemplate != nil {
			item.MetadataTemplateID = item.MetadataTemplate.ID
		}
	}
	if len(ruleData) > 0 {
		if err := json.Unmarshal(ruleData, &item.Rules); err != nil {
			return Endpoint{}, err
		}
	}
	item.TokenKey = tokenHash(tokenIdentity)
	item.BodyTemplate = template
	item.Conditions = []Condition{}
	if len(conditions) > 0 {
		if err := json.Unmarshal(conditions, &item.Conditions); err != nil {
			return Endpoint{}, err
		}
	}
	return item, nil
}
func templateValue(template json.RawMessage) any {
	if len(template) == 0 {
		return nil
	}
	return string(template)
}

func (r *Repository) List(ctx context.Context) ([]Endpoint, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+endpointColumns+` FROM bmsp_middleware_webhook_endpoints WHERE `+tenant.Filter(ctx, "customer_id")+` ORDER BY created_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Endpoint{}
	for rows.Next() {
		item, err := scanEndpoint(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
func (r *Repository) Create(ctx context.Context, input CreateRequest, hash string) (Endpoint, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Endpoint{}, err
	}
	defer tx.Rollback()
	conditions, _ := json.Marshal(input.Conditions)
	item, err := scanEndpoint(tx.QueryRowContext(ctx,
		`INSERT INTO bmsp_middleware_webhook_endpoints (name, description, destination_url, destination_method, body_mode, body_template, conditions, token_hash, token_value, capture_only,customer_id)
         VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7::jsonb, $8, $9, $10,$11) RETURNING `+endpointColumns,
		input.Name, input.Description, input.DestinationURL, input.DestinationMethod, input.BodyMode, templateValue(input.BodyTemplate), string(conditions), hash, input.Token, input.CaptureOnly, tenant.ID(ctx)))
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return Endpoint{}, ErrDuplicate
	}
	if err != nil {
		return Endpoint{}, err
	}
	item.MetadataTemplate, err = saveEndpointMetadata(ctx, tx, item.ID, input.MetadataTemplateID)
	if err != nil {
		return Endpoint{}, err
	}
	item.MetadataTemplateID = input.MetadataTemplateID
	if len(input.Rules) > 0 {
		item.Rules, err = saveRuleSet(ctx, tx, item.ID, input.Rules)
		if err != nil {
			return Endpoint{}, err
		}
	}
	if err = saveTemplateSource(ctx, tx, item.ID, input.BodyTemplateSource); err != nil {
		return Endpoint{}, err
	}
	if err = tx.Commit(); err != nil {
		return Endpoint{}, err
	}
	item.BodyTemplateSource = input.BodyTemplateSource
	return item, nil
}
func (r *Repository) FindByToken(ctx context.Context, token, legacyHash string) (Endpoint, error) {
	item, err := scanEndpoint(r.db.QueryRowContext(ctx, `SELECT `+endpointColumns+` FROM bmsp_middleware_webhook_endpoints WHERE (token_value = $1 OR btrim(token_hash::text) = $1 OR btrim(token_hash::text) = $2) AND `+tenant.Filter(ctx, "customer_id")+` ORDER BY CASE WHEN token_value = $1 THEN 0 WHEN btrim(token_hash::text) = $1 THEN 1 ELSE 2 END LIMIT 1`, token, legacyHash))
	if errors.Is(err, sql.ErrNoRows) {
		return Endpoint{}, ErrToken
	}
	return item, err
}
func (r *Repository) Update(ctx context.Context, id string, input UpdateRequest) (Endpoint, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Endpoint{}, err
	}
	defer tx.Rollback()
	conditions, _ := json.Marshal(input.Conditions)
	item, err := scanEndpoint(tx.QueryRowContext(ctx,
		`UPDATE bmsp_middleware_webhook_endpoints SET name = $1, description = $2, destination_url = $3, destination_method = $4,
         body_mode = $5, body_template = $6::jsonb, conditions = $7::jsonb, capture_only = $9, token_value = CASE WHEN $10 = '' THEN token_value ELSE $10 END, token_hash = CASE WHEN $10 = '' OR token_value=$10 OR btrim(token_hash::text)=$10 OR btrim(token_hash::text)=$12 THEN token_hash ELSE $11 END WHERE id = $8 AND `+tenant.Filter(ctx, "customer_id")+` RETURNING `+endpointColumns,
		input.Name, input.Description, input.DestinationURL, input.DestinationMethod, input.BodyMode, templateValue(input.BodyTemplate), string(conditions), id, input.CaptureOnly, input.Token, input.Token, tokenHash(input.Token)))
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return Endpoint{}, ErrDuplicate
	}
	if errors.Is(err, sql.ErrNoRows) {
		return Endpoint{}, ErrNotFound
	}
	if err != nil {
		return Endpoint{}, err
	}
	if item.Rules != nil && len(input.Conditions) > 0 && len(input.Rules) == 0 {
		return Endpoint{}, ErrInvalid
	}
	if len(input.Rules) > 0 {
		item.Rules, err = saveRuleSet(ctx, tx, id, input.Rules)
		if err != nil {
			return Endpoint{}, err
		}
	}
	if input.MetadataTemplateID != nil {
		item.MetadataTemplate, err = saveEndpointMetadata(ctx, tx, id, *input.MetadataTemplateID)
		if err != nil {
			return Endpoint{}, err
		}
		item.MetadataTemplateID = *input.MetadataTemplateID
	}
	if err = saveTemplateSource(ctx, tx, id, input.BodyTemplateSource); err != nil {
		return Endpoint{}, err
	}
	if err = tx.Commit(); err != nil {
		return Endpoint{}, err
	}
	item.BodyTemplateSource = input.BodyTemplateSource
	return item, nil
}
func saveTemplateSource(ctx context.Context, tx *sql.Tx, id, source string) error {
	if source == "" {
		_, err := tx.ExecContext(ctx, `UPDATE bmsp_middleware_webhook_templates SET source='' WHERE endpoint_id=$1`, id)
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO bmsp_middleware_webhook_templates(endpoint_id,source) VALUES($1,$2) ON CONFLICT(endpoint_id) DO UPDATE SET source=EXCLUDED.source`, id, source)
	return err
}
func (r *Repository) Delete(ctx context.Context, id string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `DELETE FROM bmsp_middleware_webhook_endpoints WHERE id = $1 AND `+tenant.Filter(ctx, "customer_id"), id)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM bmsp_middleware_sample_sessions WHERE endpoint_id=$1`, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repository) SaveSample(ctx context.Context, id string, method, contentType string, body []byte, token string) error {
	return r.SaveSampleWithSession(ctx, id, method, contentType, body, token, &Sample{})
}
func (r *Repository) SaveSampleWithSession(ctx context.Context, id string, method, contentType string, body []byte, token string, sample *Sample) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if body == nil {
		body = []byte{}
	}
	_, err = tx.ExecContext(ctx, `WITH remembered AS (UPDATE bmsp_middleware_webhook_endpoints SET token_value=$5 WHERE id=$1 AND token_value IS NULL)
		INSERT INTO bmsp_middleware_webhook_samples(endpoint_id,request_method,content_type,body)
        VALUES($1,$2,$3,$4) ON CONFLICT(endpoint_id) DO UPDATE SET request_method=EXCLUDED.request_method,
        content_type=EXCLUDED.content_type,body=EXCLUDED.body,received_at=NOW()`, id, method, contentType, body, token)
	if err != nil {
		return err
	}
	if sample.Session == "" {
		_, err = tx.ExecContext(ctx, `DELETE FROM bmsp_middleware_sample_sessions WHERE endpoint_id=$1`, id)
	} else {
		_, err = tx.ExecContext(ctx, `INSERT INTO bmsp_middleware_sample_sessions(endpoint_id,session_id,metadatas) VALUES($1,$2,$3::jsonb) ON CONFLICT(endpoint_id) DO UPDATE SET session_id=EXCLUDED.session_id,metadatas=EXCLUDED.metadatas`, id, sample.Session, string(sample.Metadatas))
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}
func (r *Repository) GetSample(ctx context.Context, id string) (Sample, error) {
	var sample Sample
	// A sample without a session has SQL NULL metadata. Scan through []byte so
	// the missing value remains nil rather than failing JSON value conversion.
	var body, metadata []byte
	err := r.db.QueryRowContext(ctx, `SELECT s.request_method,s.content_type,s.body,s.received_at,COALESCE(c.session_id::text,''),c.metadatas FROM bmsp_middleware_webhook_samples s JOIN bmsp_middleware_webhook_endpoints e ON e.id=s.endpoint_id LEFT JOIN bmsp_middleware_sample_sessions c ON c.endpoint_id=s.endpoint_id WHERE s.endpoint_id=$1 AND `+tenant.Filter(ctx, "e.customer_id"), id).Scan(&sample.Method, &sample.ContentType, &body, &sample.ReceivedAt, &sample.Session, &metadata)
	if errors.Is(err, sql.ErrNoRows) {
		return Sample{}, ErrNoSample
	}
	sample.Body = string(body)
	sample.Metadatas = metadata
	return sample, err
}
