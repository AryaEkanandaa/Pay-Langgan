package catalog

import (
	"database/sql"
	"fmt"

	"github.com/lib/pq"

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

// addOnColumns counts subscriptions that are not cancelled and still carry the
// add-on, and reports an open price change request. Queries join services s.
const addOnColumns = `a.id, a.service_id, a.name, a.price, a.billing_cycle, a.visible_in_checkout, a.meta, a.archived_at, a.approval_status, a.created_at,
	(SELECT COUNT(*) FROM subscription_add_ons sa JOIN subscriptions su ON su.id = sa.subscription_id
		WHERE sa.add_on_id = a.id AND su.status <> 'cancelled') AS subscription_count,
	EXISTS (SELECT 1 FROM pricing_approvals pa WHERE pa.business_id = s.business_id AND pa.entity_type = 'add_on'
		AND pa.entity_id = a.id AND pa.status = 'pending') AS pending_pricing`

func (r *AddOnRepository) FindAllByBusinessID(businessID string, page, limit int, search string) ([]models.AddOn, int, error) {
	where := ` FROM add_ons a JOIN services s ON s.id = a.service_id WHERE s.business_id = $1`
	args := []interface{}{businessID}
	if search != "" {
		where += ` AND a.name ILIKE '%' || $2 || '%'`
		args = append(args, search)
	}

	var total int
	if err := r.db.Get(&total, `SELECT COUNT(*)`+where, args...); err != nil {
		return nil, 0, fmt.Errorf("count add-ons: %w", err)
	}

	query := `SELECT ` + addOnColumns + where +
		fmt.Sprintf(` ORDER BY a.created_at DESC, a.id DESC LIMIT $%d OFFSET $%d`, len(args)+1, len(args)+2)
	args = append(args, limit, (page-1)*limit)
	var addOns []models.AddOn
	if err := r.db.Select(&addOns, query, args...); err != nil {
		return nil, 0, fmt.Errorf("find add-ons: %w", err)
	}
	if err := r.loadAttachments(addOns); err != nil {
		return nil, 0, err
	}
	return addOns, total, nil
}

func (r *AddOnRepository) loadAttachments(addOns []models.AddOn) error {
	if len(addOns) == 0 {
		return nil
	}
	ids := make([]string, len(addOns))
	index := make(map[string]int, len(addOns))
	for i := range addOns {
		ids[i] = addOns[i].ID
		index[addOns[i].ID] = i
		addOns[i].Attachments = []models.AddOnAttachment{}
	}
	var rows []models.AddOnAttachment
	err := r.db.Select(&rows, `SELECT pa.product_id, pa.add_on_id, pa.attachment FROM product_add_ons pa
		WHERE pa.add_on_id = ANY($1::uuid[]) ORDER BY pa.created_at, pa.product_id`, pq.Array(ids))
	if err != nil {
		return fmt.Errorf("find add-on attachments: %w", err)
	}
	for _, row := range rows {
		i := index[row.AddOnID]
		addOns[i].Attachments = append(addOns[i].Attachments, row)
	}
	return nil
}

func (r *AddOnRepository) FindByIDAndBusinessID(id string, businessID string) (*models.AddOn, error) {
	query := `SELECT ` + addOnColumns + ` FROM add_ons a JOIN services s ON s.id = a.service_id
		WHERE a.id = $1 AND s.business_id = $2`
	var addOn models.AddOn
	err := r.db.Get(&addOn, query, id, businessID)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("find add-on by id: %w", err)
	}
	list := []models.AddOn{addOn}
	if err := r.loadAttachments(list); err != nil {
		return nil, err
	}
	return &list[0], nil
}

// FindByID reads an add-on without its attachments or counts.
func (r *AddOnRepository) FindByID(id string) (*models.AddOn, error) {
	var addOn models.AddOn
	err := r.db.Get(&addOn, `SELECT id, service_id, name, price, billing_cycle, visible_in_checkout, meta, archived_at, approval_status, created_at
		FROM add_ons WHERE id = $1`, id)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("find add-on by id: %w", err)
	}
	return &addOn, nil
}

// FindByIDs reads several add-ons in one query, keyed by ID, without their
// attachments or counts. IDs that do not exist are absent from the map.
func (r *AddOnRepository) FindByIDs(ids []string) (map[string]models.AddOn, error) {
	found := make(map[string]models.AddOn, len(ids))
	if len(ids) == 0 {
		return found, nil
	}
	var addOns []models.AddOn
	if err := r.db.Select(&addOns, `SELECT id, service_id, name, price, billing_cycle, visible_in_checkout, meta, archived_at, approval_status, created_at
		FROM add_ons WHERE id = ANY($1::uuid[])`, pq.Array(ids)); err != nil {
		return nil, fmt.Errorf("find add-ons by id: %w", err)
	}
	for _, a := range addOns {
		found[a.ID] = a
	}
	return found, nil
}

// FindForProduct returns the add-ons offered on a product: attached to it,
// approved and not archived. Hidden add-ons are included; callers decide where they apply.
func (r *AddOnRepository) FindForProduct(q sqlxQueryer, productID, businessID string) ([]models.ProductAddOn, error) {
	var items []models.ProductAddOn
	err := q.Select(&items, productAddOnsQuery, productID, businessID)
	if err != nil {
		return nil, fmt.Errorf("find product add-ons: %w", err)
	}
	return items, nil
}

const productAddOnsQuery = `SELECT a.id, a.name, a.price, a.billing_cycle, a.visible_in_checkout, pa.attachment
	FROM product_add_ons pa
	JOIN add_ons a ON a.id = pa.add_on_id
	JOIN products p ON p.id = pa.product_id
	JOIN services s ON s.id = p.service_id
	WHERE pa.product_id = $1 AND s.business_id = $2 AND a.service_id = p.service_id AND a.archived_at IS NULL
	  AND a.approval_status = 'approved'
	ORDER BY CASE pa.attachment WHEN 'mandatory' THEN 0 WHEN 'recommended' THEN 1 ELSE 2 END, a.created_at, a.id`

// sqlxQueryer is satisfied by both the pool and a transaction.
type sqlxQueryer interface {
	Select(dest interface{}, query string, args ...interface{}) error
}

func (r *AddOnRepository) Create(addOn *models.AddOn, attachments []models.AddOnAttachment, entries ...models.AuditLog) error {
	return r.CreateThen(addOn, attachments, nil, entries...)
}

// CreateThen creates the add-on and runs then in the same transaction with
// the new add-on ID (used to file the approval request of a pending add-on).
func (r *AddOnRepository) CreateThen(addOn *models.AddOn, attachments []models.AddOnAttachment, then func(q audit.Execer, id string) error, entries ...models.AuditLog) error {
	return audit.Run(r.db, entries, func(q audit.Execer) (string, error) {
		if addOn.Meta == nil {
			addOn.Meta = make(models.JSONMap)
		}
		if addOn.ApprovalStatus == "" {
			addOn.ApprovalStatus = models.ApprovalApproved
		}
		query := `INSERT INTO add_ons (service_id, name, price, billing_cycle, visible_in_checkout, meta, approval_status, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, (NOW() AT TIME ZONE 'UTC'))
			RETURNING id, created_at`
		err := q.QueryRow(query, addOn.ServiceID, addOn.Name, addOn.Price, addOn.BillingCycle, addOn.VisibleInCheckout, addOn.Meta, addOn.ApprovalStatus).
			Scan(&addOn.ID, &addOn.CreatedAt)
		if err != nil {
			return "", fmt.Errorf("create add-on: %w", err)
		}
		addOn.Attachments = []models.AddOnAttachment{}
		for _, item := range attachments {
			if _, err = q.Exec(`INSERT INTO product_add_ons (product_id, add_on_id, attachment) VALUES ($1, $2, $3)`, item.ProductID, addOn.ID, item.Attachment); err != nil {
				return "", fmt.Errorf("attach add-on: %w", err)
			}
			item.AddOnID = addOn.ID
			addOn.Attachments = append(addOn.Attachments, item)
		}
		if then != nil {
			if err = then(q, addOn.ID); err != nil {
				return "", err
			}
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
		if err = refreshCreateRequest(q, models.PricingEntityAddOn, addOn.ID, addOn.Name, addOn.PricingOf()); err != nil {
			return "", err
		}
		return addOn.ID, nil
	})
}

// SetArchived archives (archived=true) or restores an add-on.
func (r *AddOnRepository) SetArchived(id string, archived bool, entries ...models.AuditLog) error {
	return audit.Run(r.db, entries, func(q audit.Execer) (string, error) {
		_, err := q.Exec(`UPDATE add_ons SET archived_at = CASE WHEN $2 THEN COALESCE(archived_at, NOW()) END WHERE id = $1`, id, archived)
		if err != nil {
			return "", fmt.Errorf("archive add-on: %w", err)
		}
		return id, nil
	})
}

// Attach attaches an add-on to a product, or changes how it is attached.
func (r *AddOnRepository) Attach(productID, addOnID, attachment string, entries ...models.AuditLog) error {
	return audit.Run(r.db, entries, func(q audit.Execer) (string, error) {
		_, err := q.Exec(`INSERT INTO product_add_ons (product_id, add_on_id, attachment) VALUES ($1, $2, $3)
			ON CONFLICT (product_id, add_on_id) DO UPDATE SET attachment = EXCLUDED.attachment`, productID, addOnID, attachment)
		if err != nil {
			return "", fmt.Errorf("attach add-on: %w", err)
		}
		return addOnID, nil
	})
}

// Detach removes an add-on from a product. Subscriptions that already carry it keep it.
func (r *AddOnRepository) Detach(productID, addOnID string, entries ...models.AuditLog) (bool, error) {
	removed := false
	err := audit.Run(r.db, entries, func(q audit.Execer) (string, error) {
		res, err := q.Exec(`DELETE FROM product_add_ons WHERE product_id = $1 AND add_on_id = $2`, productID, addOnID)
		if err != nil {
			return "", fmt.Errorf("detach add-on: %w", err)
		}
		n, _ := res.RowsAffected()
		removed = n > 0
		if !removed {
			return "", errNothingChanged
		}
		return addOnID, nil
	})
	if err == errNothingChanged {
		return false, nil
	}
	return removed, err
}

func (r *AddOnRepository) DeleteByIDAndBusinessID(id string, businessID string, entries ...models.AuditLog) error {
	return audit.Run(r.db, entries, func(q audit.Execer) (string, error) {
		query := `DELETE FROM add_ons a USING services s
			WHERE a.service_id = s.id AND a.id = $1 AND s.business_id = $2`
		if _, err := q.Exec(query, id, businessID); err != nil {
			return "", inUse(err, "add-on")
		}
		return id, nil
	})
}
