package coupon

import (
	"database/sql"
	"encoding/json"
	"fmt"

	"pay-langgan/internal/database"
	"pay-langgan/internal/models"
	"pay-langgan/internal/repositories/audit"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

// couponColumns are the columns read into models.Coupon. pending_pricing
// reports an open request to change the discount of an approved coupon.
const couponColumns = `id, business_id, code, discount_type, discount_value, max_usage, used_count, expires_at, duration, duration_cycles, deleted_at, created_at, approval_status,
		EXISTS (SELECT 1 FROM pricing_approvals pa WHERE pa.business_id = coupons.business_id AND pa.entity_type = 'coupon'
			AND pa.entity_id = coupons.id AND pa.status = 'pending' AND pa.change->>'kind' = 'update') AS pending_pricing`

type CouponRepository struct {
	db *database.DB
}

func NewCouponRepository(db *database.DB) *CouponRepository {
	return &CouponRepository{db: db}
}

func (r *CouponRepository) FindAll(businessID string, page, limit int, search string) ([]models.Coupon, int, error) {
	countQuery := `SELECT COUNT(*) FROM coupons WHERE business_id = $1 AND deleted_at IS NULL`
	args := []interface{}{businessID}
	argIdx := 2

	if search != "" {
		countQuery += fmt.Sprintf(" AND code ILIKE '%%%%' || $%d || '%%%%'", argIdx)
		args = append(args, search)
		argIdx++
	}

	var total int
	err := r.db.Get(&total, countQuery, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("count coupons: %w", err)
	}

	offset := (page - 1) * limit
	dataQuery := `SELECT ` + couponColumns + `
		FROM coupons WHERE business_id = $1 AND deleted_at IS NULL`
	dataArgs := []interface{}{businessID}
	dataIdx := 2

	if search != "" {
		dataQuery += fmt.Sprintf(" AND code ILIKE '%%%%' || $%d || '%%%%'", dataIdx)
		dataArgs = append(dataArgs, search)
		dataIdx++
	}

	dataQuery += fmt.Sprintf(" ORDER BY created_at DESC, id DESC LIMIT $%d OFFSET $%d", dataIdx, dataIdx+1)
	dataArgs = append(dataArgs, limit, offset)

	var coupons []models.Coupon
	err = r.db.Select(&coupons, dataQuery, dataArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("find coupons: %w", err)
	}

	return coupons, total, nil
}

// FindByIDAndBusinessID returns a coupon that is not deleted, or nil.
func (r *CouponRepository) FindByIDAndBusinessID(id string, businessID string) (*models.Coupon, error) {
	return r.findByID(id, businessID, false)
}

// FindByIDIncludingDeleted also returns a deleted coupon: subscriptions that
// used it still show and keep its discount.
func (r *CouponRepository) FindByIDIncludingDeleted(id string, businessID string) (*models.Coupon, error) {
	return r.findByID(id, businessID, true)
}

func (r *CouponRepository) findByID(id string, businessID string, deleted bool) (*models.Coupon, error) {
	query := `SELECT ` + couponColumns + `
		FROM coupons WHERE id = $1 AND business_id = $2`
	if !deleted {
		query += ` AND deleted_at IS NULL`
	}
	var coupon models.Coupon
	err := r.db.Get(&coupon, query, id, businessID)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("find coupon by id: %w", err)
	}
	return &coupon, nil
}

// FindByIDsIncludingDeleted reads several coupons of a business in one query,
// keyed by ID, deleted ones included. IDs that do not exist are absent.
func (r *CouponRepository) FindByIDsIncludingDeleted(ids []string, businessID string) (map[string]models.Coupon, error) {
	found := make(map[string]models.Coupon, len(ids))
	if len(ids) == 0 {
		return found, nil
	}
	var coupons []models.Coupon
	if err := r.db.Select(&coupons, `SELECT `+couponColumns+`
		FROM coupons WHERE id = ANY($1::uuid[]) AND business_id = $2`, pq.Array(ids), businessID); err != nil {
		return nil, fmt.Errorf("find coupons by id: %w", err)
	}
	for _, c := range coupons {
		found[c.ID] = c
	}
	return found, nil
}

func (r *CouponRepository) FindByCode(businessID, code string) (*models.Coupon, error) {
	query := `SELECT ` + couponColumns + `
		FROM coupons WHERE business_id = $1 AND code = $2 AND deleted_at IS NULL`
	var coupon models.Coupon
	err := r.db.Get(&coupon, query, businessID, code)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("find coupon by code: %w", err)
	}
	return &coupon, nil
}

func (r *CouponRepository) Create(coupon *models.Coupon, entries ...models.AuditLog) error {
	return r.CreateThen(coupon, nil, entries...)
}

// CreateThen creates the coupon and runs then in the same transaction, with
// the new coupon ID (used to file the approval request of a pending coupon).
func (r *CouponRepository) CreateThen(coupon *models.Coupon, then func(q audit.Execer, id string) error, entries ...models.AuditLog) error {
	return audit.Run(r.db, entries, func(q audit.Execer) (string, error) {
		if coupon.ApprovalStatus == "" {
			coupon.ApprovalStatus = models.ApprovalApproved
		}
		if coupon.Duration == "" {
			coupon.Duration = models.CouponOnce
		}
		query := `INSERT INTO coupons (business_id, code, discount_type, discount_value, max_usage, expires_at, duration, duration_cycles, approval_status, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, (NOW() AT TIME ZONE 'UTC'))
			RETURNING id, created_at`
		err := q.QueryRow(query, coupon.BusinessID, coupon.Code, coupon.DiscountType, coupon.DiscountValue, coupon.MaxUsage, coupon.ExpiresAt, coupon.Duration, coupon.DurationCycles, coupon.ApprovalStatus).
			Scan(&coupon.ID, &coupon.CreatedAt)
		if err != nil {
			if isPGUniqueViolation(err) {
				return "", fmt.Errorf("%w: coupon code already exists", ErrDuplicate)
			}
			return "", fmt.Errorf("create coupon: %w", err)
		}
		if then != nil {
			if err := then(q, coupon.ID); err != nil {
				return "", err
			}
		}
		return coupon.ID, nil
	})
}

func (r *CouponRepository) Update(coupon *models.Coupon, entries ...models.AuditLog) error {
	return audit.Run(r.db, entries, func(q audit.Execer) (string, error) {
		query := `UPDATE coupons SET code = $1, discount_type = $2, discount_value = $3, max_usage = $4, expires_at = $5, duration = $6, duration_cycles = $7
			WHERE id = $8 AND business_id = $9 AND deleted_at IS NULL`
		_, err := q.Exec(query, coupon.Code, coupon.DiscountType, coupon.DiscountValue, coupon.MaxUsage, coupon.ExpiresAt, coupon.Duration, coupon.DurationCycles, coupon.ID, coupon.BusinessID)
		if err != nil {
			if isPGUniqueViolation(err) {
				return "", fmt.Errorf("%w: coupon code already exists", ErrDuplicate)
			}
			return "", fmt.Errorf("update coupon: %w", err)
		}
		// A coupon still waiting for approval is approved as it stands: keep
		// its request showing the values an admin will approve.
		after, err := json.Marshal(coupon.PricingOf())
		if err != nil {
			return "", err
		}
		if _, err = q.Exec(`UPDATE pricing_approvals SET change = jsonb_set(jsonb_set(change, '{after}', $1::jsonb), '{label}', to_jsonb($2::text))
			WHERE business_id = $3 AND entity_type = 'coupon' AND entity_id = $4 AND status = 'pending' AND change->>'kind' = 'create'`,
			string(after), coupon.Code, coupon.BusinessID, coupon.ID); err != nil {
			return "", fmt.Errorf("refresh coupon approval: %w", err)
		}
		return coupon.ID, nil
	})
}

func (r *CouponRepository) UpdateTx(tx *sqlx.Tx, coupon *models.Coupon) error {
	query := `UPDATE coupons SET code = $1, discount_type = $2, discount_value = $3, max_usage = $4, expires_at = $5, duration = $6, duration_cycles = $7
		WHERE id = $8 AND business_id = $9 AND deleted_at IS NULL`
	_, err := tx.Exec(query, coupon.Code, coupon.DiscountType, coupon.DiscountValue, coupon.MaxUsage, coupon.ExpiresAt, coupon.Duration, coupon.DurationCycles, coupon.ID, coupon.BusinessID)
	if err != nil {
		if isPGUniqueViolation(err) {
			return fmt.Errorf("%w: coupon code already exists", ErrDuplicate)
		}
		return fmt.Errorf("update coupon: %w", err)
	}
	return nil
}

func (r *CouponRepository) IncrementUsageTx(tx *sqlx.Tx, id string, businessID string) error {
	query := `UPDATE coupons
		SET used_count = used_count + 1
		WHERE id = $1 AND business_id = $2 AND approval_status = 'approved' AND deleted_at IS NULL
		  AND (max_usage IS NULL OR used_count < max_usage)`
	result, err := tx.Exec(query, id, businessID)
	if err != nil {
		return fmt.Errorf("increment coupon usage: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check coupon usage update: %w", err)
	}
	if rows == 0 {
		return ErrUsageLimit
	}
	return nil
}

func (r *CouponRepository) DecrementUsageTx(tx *sqlx.Tx, id string, businessID string) error {
	query := `UPDATE coupons
		SET used_count = GREATEST(used_count - 1, 0)
		WHERE id = $1 AND business_id = $2`
	if _, err := tx.Exec(query, id, businessID); err != nil {
		return fmt.Errorf("decrement coupon usage: %w", err)
	}
	return nil
}

// Delete marks the coupon deleted: it disappears from the list and can no
// longer be applied, while subscriptions that use it keep their discount. Its
// open approval requests are closed as rejected.
func (r *CouponRepository) Delete(id string, businessID string, entries ...models.AuditLog) error {
	return audit.Run(r.db, entries, func(q audit.Execer) (string, error) {
		query := `UPDATE coupons SET deleted_at = NOW() WHERE id = $1 AND business_id = $2 AND deleted_at IS NULL`
		_, err := q.Exec(query, id, businessID)
		if err != nil {
			return "", fmt.Errorf("delete coupon: %w", err)
		}
		if _, err = q.Exec(`UPDATE pricing_approvals SET status = 'rejected', decided_at = NOW()
			WHERE business_id = $1 AND entity_type = 'coupon' AND entity_id = $2 AND status = 'pending'`, businessID, id); err != nil {
			return "", fmt.Errorf("close coupon approvals: %w", err)
		}
		return id, nil
	})
}
