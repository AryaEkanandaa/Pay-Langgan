// Package notifications counts what the dashboard sidebar marks with a
// number: price approvals waiting for an admin, team activity the user has
// not opened yet, and new webhook logs.
package notifications

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"pay-langgan/internal/database"
	"pay-langgan/internal/models"
	"pay-langgan/internal/utils"
)

// Counts are per user: a count the role cannot open is always 0.
type Counts struct {
	Approvals int       `db:"approvals" json:"approvals"`
	Activity  int       `db:"activity" json:"activity"`
	Webhooks  int       `db:"webhooks" json:"webhooks"`
	CheckedAt time.Time `db:"checked_at" json:"checked_at"`
}

type Service struct {
	db *database.DB
}

func NewService(db *database.DB) *Service { return &Service{db: db} }

// Counts reads every number in one query. Activity by the user themself is
// never new to them.
func (s *Service) Counts(ctx context.Context, businessID, userID string, role models.Role) (*Counts, error) {
	if businessID == "" || !utils.IsID(userID) {
		return nil, utils.ErrUnauthorized
	}
	admin := role == models.RoleAdmin
	activity := admin || role == models.RoleFinance
	result := &Counts{}
	err := s.db.GetContext(ctx, result, `SELECT NOW() AS checked_at,
	CASE WHEN $3::boolean THEN (SELECT COUNT(*) FROM pricing_approvals a WHERE a.business_id=u.business_id AND a.status='pending') ELSE 0 END AS approvals,
	CASE WHEN $4::boolean THEN (SELECT COUNT(*) FROM audit_logs l WHERE l.business_id=u.business_id AND l.user_id IS DISTINCT FROM u.id
		AND l.created_at>u.activity_last_seen_at AND l.created_at<=NOW()) ELSE 0 END AS activity,
	CASE WHEN $3::boolean THEN (SELECT COUNT(*) FROM business_webhook_logs w WHERE w.business_id=u.business_id
		AND w.received_at>u.webhook_logs_last_seen_at AND w.received_at<=NOW()) ELSE 0 END AS webhooks
	FROM users u WHERE u.id=$1 AND u.business_id=$2`, userID, businessID, admin, activity)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, utils.ErrUnauthorized
	}
	return result, err
}

// MarkActivitySeen moves the user's Aktivitas cursor to through: never
// backwards (another device may have read newer entries) and never past now.
func (s *Service) MarkActivitySeen(ctx context.Context, businessID, userID string, role models.Role, through time.Time) (*Counts, error) {
	if businessID == "" || !utils.IsID(userID) {
		return nil, utils.ErrUnauthorized
	}
	if through.IsZero() {
		return nil, utils.ErrBadRequest
	}
	result, err := s.db.ExecContext(ctx, `UPDATE users SET activity_last_seen_at=GREATEST(activity_last_seen_at,LEAST($1::timestamptz,NOW())) WHERE id=$2 AND business_id=$3`, through, userID, businessID)
	if err != nil {
		return nil, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}
	if n != 1 {
		return nil, utils.ErrUnauthorized
	}
	return s.Counts(ctx, businessID, userID, role)
}
