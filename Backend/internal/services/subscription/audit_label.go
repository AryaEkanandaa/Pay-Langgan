package subscription

import (
	"fmt"

	"pay-langgan/internal/models"

	"github.com/jmoiron/sqlx"
)

// subscriptionAuditLabel stores the customer and plan names with an audit
// entry, so the activity log stays readable after either is renamed or removed.
func subscriptionAuditLabel(tx *sqlx.Tx, id string) (models.JSONMap, error) {
	var row struct {
		Customer string `db:"customer"`
		Plan     string `db:"plan"`
	}
	if err := tx.Get(&row, `SELECT c.name AS customer, p.name AS plan FROM subscriptions s
		JOIN customers c ON c.id=s.customer_id JOIN plans p ON p.id=s.plan_id WHERE s.id=$1`, id); err != nil {
		return nil, fmt.Errorf("read subscription audit label: %w", err)
	}
	return models.JSONMap{"customer": row.Customer, "plan": row.Plan}, nil
}
