package catalog

import (
	"database/sql"
	"fmt"

	"pay-langgan/internal/database"
	"pay-langgan/internal/models"
	"pay-langgan/internal/repositories/audit"
)

type AddOnRepository struct {
	db *database.DB
}

func NewAddOnRepository(db *database.DB) *AddOnRepository {
	return &AddOnRepository{db: db}
}

func (r *AddOnRepository) FindAllByBusinessID(businessID string, page, limit int, search string) ([]models.AddOn, int, error) {
	countQuery := `SELECT COUNT(*) FROM add_ons a
		JOIN products p ON p.id = a.product_id
		JOIN services s ON s.id = p.service_id
		WHERE s.business_id = $1`
	args := []interface{}{businessID}
	argIdx := 2

	if search != "" {
		countQuery += fmt.Sprintf(" AND a.name ILIKE '%%%%' || $%d || '%%%%'", argIdx)
		args = append(args, search)
		argIdx++
	}

	var total int
	err := r.db.Get(&total, countQuery, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("count add-ons: %w", err)
	}

	offset := (page - 1) * limit
	dataQuery := `SELECT a.id, a.product_id, a.name, a.price, a.billing_cycle, a.visible_in_checkout, a.meta, a.created_at
		FROM add_ons a
		JOIN products p ON p.id = a.product_id
		JOIN services s ON s.id = p.service_id
		WHERE s.business_id = $1`
	dataArgs := []interface{}{businessID}
	dataIdx := 2

	if search != "" {
		dataQuery += fmt.Sprintf(" AND a.name ILIKE '%%%%' || $%d || '%%%%'", dataIdx)
		dataArgs = append(dataArgs, search)
		dataIdx++
	}

	dataQuery += fmt.Sprintf(" ORDER BY a.created_at DESC, a.id DESC LIMIT $%d OFFSET $%d", dataIdx, dataIdx+1)
	dataArgs = append(dataArgs, limit, offset)

	var addOns []models.AddOn
	err = r.db.Select(&addOns, dataQuery, dataArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("find add-ons: %w", err)
	}

	return addOns, total, nil
}

func (r *AddOnRepository) FindByIDAndBusinessID(id string, businessID string) (*models.AddOn, error) {
	query := `SELECT a.id, a.product_id, a.name, a.price, a.billing_cycle, a.visible_in_checkout, a.meta, a.created_at
		FROM add_ons a
		JOIN products p ON p.id = a.product_id
		JOIN services s ON s.id = p.service_id
		WHERE a.id = $1 AND s.business_id = $2`
	var addOn models.AddOn
	err := r.db.Get(&addOn, query, id, businessID)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("find add-on by id: %w", err)
	}
	return &addOn, nil
}

func (r *AddOnRepository) FindByID(id string) (*models.AddOn, error) {
	query := `SELECT id, product_id, name, price, billing_cycle, visible_in_checkout, meta, created_at
		FROM add_ons WHERE id = $1`
	var addOn models.AddOn
	err := r.db.Get(&addOn, query, id)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("find add-on by id: %w", err)
	}
	return &addOn, nil
}

func (r *AddOnRepository) Create(addOn *models.AddOn, entries ...models.AuditLog) error {
	return audit.Run(r.db, entries, func(q audit.Execer) (string, error) {
		if addOn.Meta == nil {
			addOn.Meta = make(models.JSONMap)
		}
		query := `INSERT INTO add_ons (product_id, name, price, billing_cycle, visible_in_checkout, meta, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, NOW())
			RETURNING id, created_at`
		err := q.QueryRow(query, addOn.ProductID, addOn.Name, addOn.Price, addOn.BillingCycle, addOn.VisibleInCheckout, addOn.Meta).
			Scan(&addOn.ID, &addOn.CreatedAt)
		if err != nil {
			return "", fmt.Errorf("create add-on: %w", err)
		}
		return addOn.ID, nil
	})
}

func (r *AddOnRepository) Update(addOn *models.AddOn, entries ...models.AuditLog) error {
	return audit.Run(r.db, entries, func(q audit.Execer) (string, error) {
		if addOn.Meta == nil {
			addOn.Meta = make(models.JSONMap)
		}
		query := `UPDATE add_ons SET name = $1, price = $2, billing_cycle = $3, meta = $4, visible_in_checkout = $5
			WHERE id = $6`
		_, err := q.Exec(query, addOn.Name, addOn.Price, addOn.BillingCycle, addOn.Meta, addOn.VisibleInCheckout, addOn.ID)
		if err != nil {
			return "", fmt.Errorf("update add-on: %w", err)
		}
		return addOn.ID, nil
	})
}

func (r *AddOnRepository) DeleteByIDAndBusinessID(id string, businessID string, entries ...models.AuditLog) error {
	return audit.Run(r.db, entries, func(q audit.Execer) (string, error) {
		query := `DELETE FROM add_ons a
			USING products p, services s
			WHERE a.product_id = p.id AND p.service_id = s.id AND a.id = $1 AND s.business_id = $2`
		_, err := q.Exec(query, id, businessID)
		if err != nil {
			return "", fmt.Errorf("delete add-on: %w", err)
		}
		return id, nil
	})
}
