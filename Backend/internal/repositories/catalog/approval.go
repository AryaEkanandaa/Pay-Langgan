package catalog

import (
	"encoding/json"
	"fmt"

	"pay-langgan/internal/repositories/audit"
)

// refreshCreateRequest keeps the open approval request of a new, still
// pending item showing the values an admin will approve, after the item was
// edited. It changes nothing for approved items.
func refreshCreateRequest(q audit.Execer, entityType, id, label string, pricing interface{}) error {
	after, err := json.Marshal(pricing)
	if err != nil {
		return err
	}
	if _, err = q.Exec(`UPDATE pricing_approvals SET change = jsonb_set(jsonb_set(change, '{after}', $1::jsonb), '{label}', to_jsonb($2::text))
		WHERE entity_type = $3 AND entity_id = $4 AND status = 'pending' AND change->>'kind' = 'create'`,
		string(after), label, entityType, id); err != nil {
		return fmt.Errorf("refresh %s approval: %w", entityType, err)
	}
	return nil
}
