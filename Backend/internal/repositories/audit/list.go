package audit

import (
	"fmt"
	"strings"
	"time"

	"pay-langgan/internal/models"

	"github.com/lib/pq"
)

type auditRow struct {
	ID          string         `db:"id"`
	Action      string         `db:"action"`
	EntityType  string         `db:"entity_type"`
	EntityID    *string        `db:"entity_id"`
	OldValue    models.JSONMap `db:"old_value"`
	NewValue    models.JSONMap `db:"new_value"`
	CreatedAt   time.Time      `db:"created_at"`
	UserID      *string        `db:"user_id"`
	ActorName   *string        `db:"actor_name"`
	ActorRole   *string        `db:"actor_role"`
	ActorActive *bool          `db:"actor_active"`
}

// List returns one page of a business's audit log, newest first, with the
// name and role of each actor. The business filter is explicit even though
// RLS applies the same restriction.
func (r *AuditLogRepository) List(businessID string, filter models.AuditLogFilter) ([]models.AuditLogEntry, int, error) {
	where := []string{"a.business_id = $1"}
	args := []interface{}{businessID}
	add := func(condition string, value interface{}) {
		args = append(args, value)
		where = append(where, fmt.Sprintf(condition, len(args)))
	}
	if filter.UserID != "" {
		add("a.user_id = $%d", filter.UserID)
	}
	if len(filter.Actions) > 0 {
		add("a.action = ANY($%d)", pq.Array(filter.Actions))
	}
	if filter.From != nil {
		add("a.created_at >= $%d", *filter.From)
	}
	if filter.To != nil {
		add("a.created_at < $%d", *filter.To)
	}
	clause := strings.Join(where, " AND ")

	var total int
	if err := r.db.Get(&total, `SELECT COUNT(*) FROM audit_logs a WHERE `+clause, args...); err != nil {
		return nil, 0, fmt.Errorf("count audit logs: %w", err)
	}
	args = append(args, filter.Limit, (filter.Page-1)*filter.Limit)
	query := `SELECT a.id, a.action, a.entity_type, a.entity_id, a.old_value, a.new_value, a.created_at, a.user_id,
		u.name AS actor_name, u.role AS actor_role, (u.deactivated_at IS NULL) AS actor_active
		FROM audit_logs a
		LEFT JOIN users u ON u.id = a.user_id AND u.business_id = a.business_id
		WHERE ` + clause + fmt.Sprintf(` ORDER BY a.created_at DESC, a.id DESC LIMIT $%d OFFSET $%d`, len(args)-1, len(args))
	var rows []auditRow
	if err := r.db.Select(&rows, query, args...); err != nil {
		return nil, 0, fmt.Errorf("list audit logs: %w", err)
	}
	entries := make([]models.AuditLogEntry, 0, len(rows))
	for _, row := range rows {
		entry := models.AuditLogEntry{ID: row.ID, Action: row.Action, EntityType: row.EntityType, EntityID: row.EntityID,
			OldValue: row.OldValue, NewValue: row.NewValue, CreatedAt: row.CreatedAt}
		if row.UserID != nil && row.ActorName != nil {
			entry.Actor = &models.AuditActor{ID: *row.UserID, Name: *row.ActorName}
			if row.ActorRole != nil {
				entry.Actor.Role = *row.ActorRole
			}
			if row.ActorActive != nil {
				entry.Actor.Active = *row.ActorActive
			}
		}
		entries = append(entries, entry)
	}
	return entries, total, nil
}

// BusinessTimezone is the zone used to turn date filters into instants.
func (r *AuditLogRepository) BusinessTimezone(businessID string) (string, error) {
	var zone string
	err := r.db.Get(&zone, `SELECT COALESCE(NULLIF(meta->>'timezone',''),'Asia/Makassar') FROM businesses WHERE id=$1`, businessID)
	return zone, err
}
