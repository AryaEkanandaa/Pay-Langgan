package models

import "time"

// AuditActor is the team member who performed an action. Nil when the action
// was done by the system (for example a payment webhook) or the member was
// removed.
type AuditActor struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Role   string `json:"role"`
	Active bool   `json:"active"`
}

type AuditLogEntry struct {
	ID         string      `json:"id"`
	Action     string      `json:"action"`
	EntityType string      `json:"entity_type"`
	EntityID   *string     `json:"entity_id"`
	OldValue   JSONMap     `json:"old_value"`
	NewValue   JSONMap     `json:"new_value"`
	CreatedAt  time.Time   `json:"created_at"`
	Actor      *AuditActor `json:"actor"`
}

type AuditLogFilter struct {
	UserID  string
	Actions []string
	From    *time.Time
	To      *time.Time // exclusive
	Page    int
	Limit   int
}

// PlatformAuditLog is one Super Admin action, stored in platform_audit_logs.
// BusinessID is the business the action concerned, if any.
type PlatformAuditLog struct {
	ActorID    string
	BusinessID string
	Action     string
	EntityType string
	EntityID   string
	OldValue   JSONMap
	NewValue   JSONMap
}
