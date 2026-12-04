package webhook

import (
	"context"
	"database/sql"
	"encoding/json"
)

func saveRuleSet(ctx context.Context, tx *sql.Tx, id string, raw json.RawMessage) (*RuleSet, error) {
	rules, err := decodeRuleSet(raw, nil)
	if err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO bmsp_middleware_endpoint_rules(endpoint_id,rules) VALUES($1,$2::jsonb) ON CONFLICT(endpoint_id) DO UPDATE SET rules=EXCLUDED.rules`, id, string(raw))
	return rules, err
}
