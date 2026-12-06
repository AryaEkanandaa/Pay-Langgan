package catalog

import (
	"database/sql"
	"fmt"

	"pay-langgan/internal/database"
	"pay-langgan/internal/models"
	"pay-langgan/internal/repositories/audit"
)

type PlanRepository struct {
	db *database.DB
}

func NewPlanRepository(db *database.DB) *PlanRepository {
	return &PlanRepository{db: db}
}

func (r *PlanRepository) FindAllByBusinessID(businessID string, page, limit int, search string) ([]models.Plan, int, error) {
	countQuery := `SELECT COUNT(*) FROM plans pl
		JOIN products p ON p.id = pl.product_id
		JOIN services s ON s.id = p.service_id
		WHERE s.business_id = $1`
	args := []interface{}{businessID}
	argIdx := 2

	if search != "" {
		countQuery += fmt.Sprintf(" AND pl.name ILIKE '%%%%' || $%d || '%%%%'", argIdx)
		args = append(args, search)
		argIdx++
	}

	var total int
	err := r.db.Get(&total, countQuery, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("count plans: %w", err)
	}

	offset := (page - 1) * limit
	dataQuery := `SELECT pl.id, pl.public_id, pl.product_id, pl.name, pl.price, pl.billing_cycle, pl.trial_days, pl.meta, pl.archived_at, pl.approval_status, pl.created_at,
		(SELECT COUNT(*) FROM subscriptions su WHERE su.plan_id = pl.id AND su.status <> 'cancelled') AS subscription_count,
		EXISTS (SELECT 1 FROM pricing_approvals pa WHERE pa.business_id = s.business_id AND pa.entity_type = 'plan'
			AND pa.entity_id = pl.id AND pa.status = 'pending') AS pending_pricing
		FROM plans pl
		JOIN products p ON p.id = pl.product_id
		JOIN services s ON s.id = p.service_id
		WHERE s.business_id = $1`
	dataArgs := []interface{}{businessID}
	dataIdx := 2

	if search != "" {
		dataQuery += fmt.Sprintf(" AND pl.name ILIKE '%%%%' || $%d || '%%%%'", dataIdx)
		dataArgs = append(dataArgs, search)
		dataIdx++
	}

	dataQuery += fmt.Sprintf(" ORDER BY pl.created_at DESC, pl.id DESC LIMIT $%d OFFSET $%d", dataIdx, dataIdx+1)
	dataArgs = append(dataArgs, limit, offset)

	var plans []models.Plan
	err = r.db.Select(&plans, dataQuery, dataArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("find plans: %w", err)
	}

	return plans, total, nil
}

func (r *PlanRepository) FindByIDAndBusinessID(id string, businessID string) (*models.Plan, error) {
	query := `SELECT pl.id, pl.public_id, pl.product_id, pl.name, pl.price, pl.billing_cycle, pl.trial_days, pl.meta, pl.archived_at, pl.approval_status, pl.created_at,
		(SELECT COUNT(*) FROM subscriptions su WHERE su.plan_id = pl.id AND su.status <> 'cancelled') AS subscription_count,
		EXISTS (SELECT 1 FROM pricing_approvals pa WHERE pa.business_id = s.business_id AND pa.entity_type = 'plan'
			AND pa.entity_id = pl.id AND pa.status = 'pending') AS pending_pricing
		FROM plans pl
		JOIN products p ON p.id = pl.product_id
		JOIN services s ON s.id = p.service_id
		WHERE pl.id = $1 AND s.business_id = $2`
	var plan models.Plan
	err := r.db.Get(&plan, query, id, businessID)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("find plan by id: %w", err)
	}
	return &plan, nil
}

func (r *PlanRepository) FindByID(id string) (*models.Plan, error) {
	query := `SELECT pl.id, pl.public_id, pl.product_id, pl.name, pl.price, pl.billing_cycle, pl.trial_days, pl.meta, pl.archived_at, pl.approval_status, pl.created_at,
		(SELECT COUNT(*) FROM subscriptions su WHERE su.plan_id = pl.id AND su.status <> 'cancelled') AS subscription_count
		FROM plans pl WHERE pl.id = $1`
	var plan models.Plan
	err := r.db.Get(&plan, query, id)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("find plan by id: %w", err)
	}
	return &plan, nil
}

func (r *PlanRepository) Create(plan *models.Plan, entries ...models.AuditLog) error {
	return r.CreateThen(plan, nil, entries...)
}

// CreateThen creates the plan and runs then in the same transaction with the
// new plan ID (used to file the approval request of a pending plan).
func (r *PlanRepository) CreateThen(plan *models.Plan, then func(q audit.Execer, id string) error, entries ...models.AuditLog) error {
	return audit.Run(r.db, entries, func(q audit.Execer) (string, error) {
		if plan.Meta == nil {
			plan.Meta = make(models.JSONMap)
		}
		if plan.ApprovalStatus == "" {
			plan.ApprovalStatus = models.ApprovalApproved
		}
		query := `INSERT INTO plans (product_id, name, price, billing_cycle, trial_days, meta, approval_status, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, (NOW() AT TIME ZONE 'UTC'))
			RETURNING id, public_id, created_at`
		err := q.QueryRow(query, plan.ProductID, plan.Name, plan.Price, plan.BillingCycle, plan.TrialDays, plan.Meta, plan.ApprovalStatus).
			Scan(&plan.ID, &plan.PublicID, &plan.CreatedAt)
		if err != nil {
			return "", fmt.Errorf("create plan: %w", err)
		}
		if then != nil {
			if err = then(q, plan.ID); err != nil {
				return "", err
			}
		}
		return plan.ID, nil
	})
}

func (r *PlanRepository) Update(plan *models.Plan, entries ...models.AuditLog) error {
	return audit.Run(r.db, entries, func(q audit.Execer) (string, error) {
		if plan.Meta == nil {
			plan.Meta = make(models.JSONMap)
		}
		query := `UPDATE plans SET name = $1, price = $2, billing_cycle = $3, trial_days = $4, meta = $5
			WHERE id = $6`
		_, err := q.Exec(query, plan.Name, plan.Price, plan.BillingCycle, plan.TrialDays, plan.Meta, plan.ID)
		if err != nil {
			return "", fmt.Errorf("update plan: %w", err)
		}
		if err = refreshCreateRequest(q, models.PricingEntityPlan, plan.ID, plan.Name, plan.PricingOf()); err != nil {
			return "", err
		}
		return plan.ID, nil
	})
}

func (r *PlanRepository) DeleteByIDAndBusinessID(id string, businessID string, entries ...models.AuditLog) error {
	return audit.Run(r.db, entries, func(q audit.Execer) (string, error) {
		query := `DELETE FROM plans pl
			USING products p, services s
			WHERE pl.product_id = p.id AND p.service_id = s.id AND pl.id = $1 AND s.business_id = $2`
		if _, err := q.Exec(query, id, businessID); err != nil {
			return "", inUse(err, "plan")
		}
		return id, nil
	})
}

// SetArchived archives (archived=true) or restores a plan.
func (r *PlanRepository) SetArchived(id string, archived bool, entries ...models.AuditLog) error {
	return audit.Run(r.db, entries, func(q audit.Execer) (string, error) {
		_, err := q.Exec(`UPDATE plans SET archived_at = CASE WHEN $2 THEN COALESCE(archived_at, NOW()) END WHERE id = $1`, id, archived)
		if err != nil {
			return "", fmt.Errorf("archive plan: %w", err)
		}
		return id, nil
	})
}
