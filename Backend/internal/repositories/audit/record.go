package audit

import (
	"context"
	"database/sql"
	"fmt"

	"pay-langgan/internal/database"
	"pay-langgan/internal/models"

	"github.com/jmoiron/sqlx"
)

// Record writes one audit entry with the caller's transaction, so the entry
// is saved only when the action itself is committed.
func Record(ctx context.Context, tx sqlx.ExecerContext, entry models.AuditLog) error {
	if entry.OldValue == nil {
		entry.OldValue = make(models.JSONMap)
	}
	if entry.NewValue == nil {
		entry.NewValue = make(models.JSONMap)
	}
	if entry.UserID != nil && *entry.UserID == "" {
		entry.UserID = nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO audit_logs (business_id, user_id, action, entity_type, entity_id, old_value, new_value, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, NOW())`,
		entry.BusinessID, entry.UserID, entry.Action, entry.EntityType, entry.EntityID, entry.OldValue, entry.NewValue)
	if err != nil {
		return fmt.Errorf("create audit log: %w", err)
	}
	return nil
}

// RecordPlatform writes one Super Admin action with the caller's transaction.
// Empty IDs become NULL.
func RecordPlatform(ctx context.Context, tx sqlx.ExecerContext, entry models.PlatformAuditLog) error {
	if entry.OldValue == nil {
		entry.OldValue = make(models.JSONMap)
	}
	if entry.NewValue == nil {
		entry.NewValue = make(models.JSONMap)
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO platform_audit_logs (actor_id, business_id, action, entity_type, entity_id, old_value, new_value)
		VALUES (NULLIF($1,'')::uuid, NULLIF($2,'')::uuid, $3, $4, NULLIF($5,''), $6, $7)`,
		entry.ActorID, entry.BusinessID, entry.Action, entry.EntityType, entry.EntityID, entry.OldValue, entry.NewValue)
	if err != nil {
		return fmt.Errorf("create platform audit log: %w", err)
	}
	return nil
}

// Entry builds an audit entry; empty strings become NULL.
func Entry(businessID, userID, action, entityType, entityID string, oldValue, newValue models.JSONMap) models.AuditLog {
	entry := models.AuditLog{BusinessID: businessID, Action: action, EntityType: entityType, OldValue: oldValue, NewValue: newValue}
	if userID != "" {
		entry.UserID = &userID
	}
	if entityID != "" {
		entry.EntityID = &entityID
	}
	return entry
}

// Execer is the part of *database.DB and *sqlx.Tx that simple repository
// writes use, so the same code runs with or without a transaction.
type Execer interface {
	Exec(query string, args ...interface{}) (sql.Result, error)
	QueryRow(query string, args ...interface{}) *sql.Row
	Get(dest interface{}, query string, args ...interface{}) error
}

// Run executes fn and records entries in the same transaction. fn returns the
// ID of the changed row, which fills entries that have no entity ID yet.
// Without entries fn runs directly on db, exactly as before.
func Run(db *database.DB, entries []models.AuditLog, fn func(q Execer) (string, error)) error {
	if len(entries) == 0 {
		_, err := fn(db)
		return err
	}
	tx, err := db.Beginx()
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()
	id, err := fn(tx)
	if err != nil {
		return err
	}
	if err = RecordAll(context.Background(), tx, id, entries); err != nil {
		return err
	}
	return tx.Commit()
}

// RecordAll records entries, filling a missing entity ID with id.
func RecordAll(ctx context.Context, tx sqlx.ExecerContext, id string, entries []models.AuditLog) error {
	for _, entry := range entries {
		if entry.EntityID == nil && id != "" {
			entityID := id
			entry.EntityID = &entityID
		}
		if err := Record(ctx, tx, entry); err != nil {
			return err
		}
	}
	return nil
}
