package customer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/lib/pq"

	"pay-langgan/internal/database"
	"pay-langgan/internal/models"
	"pay-langgan/internal/repositories/audit"
	"pay-langgan/internal/utils"
)

// Errors for archive and delete. Each wraps utils.ErrConflict (HTTP 409).
var (
	// ErrHasHistory: the customer has subscriptions (and so possibly invoices
	// and payments); it can only be archived, never deleted.
	ErrHasHistory = fmt.Errorf("%w: pelanggan punya riwayat langganan", utils.ErrConflict)
	// ErrHasRunningSubscriptions: a subscription is still pending, in trial,
	// active or paused; it has to be cancelled before the customer is archived.
	ErrHasRunningSubscriptions = fmt.Errorf("%w: pelanggan masih punya langganan berjalan", utils.ErrConflict)
	// ErrArchived: archived customers get no new subscriptions.
	ErrArchived = fmt.Errorf("%w: pelanggan diarsipkan", utils.ErrConflict)
)

// Archive filters for FindAllByBusinessID.
const (
	ArchivedExclude = ""     // only customers that are not archived (default)
	ArchivedOnly    = "only" // only archived customers
	ArchivedAll     = "all"  // both
)

// ListFilter narrows FindAllByBusinessID.
type ListFilter struct {
	Search   string
	Status   string
	Archived string
}

const customerColumns = `c.id, c.business_id, c.name, c.email, c.contact, c.meta, c.created_at, c.archived_at`

type CustomerRepository struct {
	db *database.DB
}

func NewCustomerRepository(db *database.DB) *CustomerRepository {
	return &CustomerRepository{db: db}
}

const customerStatusSQL = `CASE
 WHEN EXISTS (SELECT 1 FROM subscriptions s WHERE s.customer_id=c.id AND s.status='active') THEN 'active'
 WHEN EXISTS (SELECT 1 FROM subscriptions s WHERE s.customer_id=c.id AND s.status='trial') THEN 'trial'
 WHEN EXISTS (SELECT 1 FROM subscriptions s WHERE s.customer_id=c.id AND s.status='pending')
 OR NOT EXISTS (SELECT 1 FROM subscriptions s WHERE s.customer_id=c.id) THEN 'prospect'
 ELSE 'inactive' END`

func (r *CustomerRepository) FindAllByBusinessID(businessID string, page, limit int, filter ListFilter) ([]models.Customer, int, error) {
	where := ` FROM customers c WHERE c.business_id = $1`
	args := []interface{}{businessID}
	argIdx := 2

	switch filter.Archived {
	case ArchivedOnly:
		where += " AND c.archived_at IS NOT NULL"
	case ArchivedAll:
	default:
		where += " AND c.archived_at IS NULL"
	}
	if filter.Search != "" {
		where += fmt.Sprintf(" AND (c.name ILIKE '%%%%' || $%d || '%%%%' OR COALESCE(c.email, '') ILIKE '%%%%' || $%d || '%%%%')", argIdx, argIdx+1)
		args = append(args, filter.Search, filter.Search)
		argIdx += 2
	}
	if filter.Status != "" {
		where += fmt.Sprintf(" AND (%s)=$%d", customerStatusSQL, argIdx)
		args = append(args, filter.Status)
		argIdx++
	}

	var total int
	err := r.db.Get(&total, "SELECT COUNT(*)"+where, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("count customers: %w", err)
	}

	offset := (page - 1) * limit
	dataQuery := `SELECT ` + customerColumns + `, ` + customerStatusSQL + ` AS status` + where
	dataArgs := append([]interface{}{}, args...)
	dataQuery += fmt.Sprintf(" ORDER BY c.created_at DESC, c.id DESC LIMIT $%d OFFSET $%d", argIdx, argIdx+1)
	dataArgs = append(dataArgs, limit, offset)

	var customers []models.Customer
	err = r.db.Select(&customers, dataQuery, dataArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("find customers: %w", err)
	}

	return customers, total, nil
}

func (r *CustomerRepository) FindByIDAndBusinessID(id string, businessID string) (*models.Customer, error) {
	query := `SELECT ` + customerColumns + ` FROM customers c WHERE c.id = $1 AND c.business_id = $2`
	var customer models.Customer
	err := r.db.Get(&customer, query, id, businessID)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("find customer by id: %w", err)
	}
	return &customer, nil
}

func (r *CustomerRepository) FindByID(id string) (*models.Customer, error) {
	query := `SELECT ` + customerColumns + ` FROM customers c WHERE c.id = $1`
	var customer models.Customer
	err := r.db.Get(&customer, query, id)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("find customer by id: %w", err)
	}
	return &customer, nil
}

func (r *CustomerRepository) Create(customer *models.Customer, entries ...models.AuditLog) error {
	if customer.Meta == nil {
		customer.Meta = make(models.JSONMap)
	}
	tx, err := r.db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if customer.Email != nil && *customer.Email != "" {
		if _, err = tx.Exec(`SELECT pg_advisory_xact_lock(hashtext($1),hashtext(lower(btrim($2))))`, customer.BusinessID, *customer.Email); err != nil {
			return err
		}
		var exists bool
		if err = tx.Get(&exists, `SELECT EXISTS(SELECT 1 FROM customers WHERE business_id=$1 AND lower(btrim(email))=lower(btrim($2)))`, customer.BusinessID, *customer.Email); err != nil {
			return err
		}
		if exists {
			return fmt.Errorf("%w: pelanggan dengan email ini sudah terdaftar", utils.ErrConflict)
		}
	}
	query := `INSERT INTO customers (business_id, name, email, contact, meta, created_at)
		VALUES ($1, $2, $3, $4, $5, (NOW() AT TIME ZONE 'UTC'))
		RETURNING id, created_at`
	err = tx.QueryRow(query, customer.BusinessID, customer.Name, customer.Email, customer.Contact, customer.Meta).
		Scan(&customer.ID, &customer.CreatedAt)
	if err != nil {
		return fmt.Errorf("create customer: %w", err)
	}
	if err = audit.RecordAll(context.Background(), tx, customer.ID, entries); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *CustomerRepository) Update(customer *models.Customer, entries ...models.AuditLog) error {
	if customer.Meta == nil {
		customer.Meta = make(models.JSONMap)
	}
	tx, err := r.db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if customer.Email != nil && *customer.Email != "" {
		if _, err = tx.Exec(`SELECT pg_advisory_xact_lock(hashtext($1),hashtext(lower(btrim($2))))`, customer.BusinessID, *customer.Email); err != nil {
			return err
		}
		var exists bool
		// Existing duplicate records remain editable when their email is unchanged.
		if err = tx.Get(&exists, `SELECT EXISTS(SELECT 1 FROM customers other WHERE other.business_id=$1
 AND other.id<>$3 AND lower(btrim(other.email))=lower(btrim($2)))
 AND EXISTS(SELECT 1 FROM customers own WHERE own.id=$3 AND own.business_id=$1
 AND lower(btrim(own.email)) IS DISTINCT FROM lower(btrim($2)))`, customer.BusinessID, *customer.Email, customer.ID); err != nil {
			return err
		}
		if exists {
			return fmt.Errorf("%w: pelanggan dengan email ini sudah terdaftar", utils.ErrConflict)
		}
	}
	query := `UPDATE customers SET name = $1, email = $2, contact = $3, meta = $4
		WHERE id = $5 AND business_id = $6`
	_, err = tx.Exec(query, customer.Name, customer.Email, customer.Contact, customer.Meta, customer.ID, customer.BusinessID)
	if err != nil {
		return fmt.Errorf("update customer: %w", err)
	}
	if err = audit.RecordAll(context.Background(), tx, customer.ID, entries); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteByIDAndBusinessID deletes a customer that has no subscriptions. A
// customer with history returns ErrHasHistory; archive it instead.
func (r *CustomerRepository) DeleteByIDAndBusinessID(id string, businessID string, entries ...models.AuditLog) error {
	return audit.Run(r.db, entries, func(q audit.Execer) (string, error) {
		if err := lockCustomer(q, id, businessID); err != nil {
			return "", err
		}
		var history bool
		if err := q.Get(&history, `SELECT EXISTS(SELECT 1 FROM subscriptions WHERE customer_id = $1)`, id); err != nil {
			return "", fmt.Errorf("check customer history: %w", err)
		}
		if history {
			return "", ErrHasHistory
		}
		_, err := q.Exec(`DELETE FROM customers WHERE id = $1 AND business_id = $2`, id, businessID)
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && (pqErr.Code == "23001" || pqErr.Code == "23503") {
			// The foreign keys (RESTRICT) refuse it even if a row slipped past the check.
			return "", ErrHasHistory
		}
		if err != nil {
			return "", fmt.Errorf("delete customer: %w", err)
		}
		return id, nil
	})
}

// Archive hides a customer from the list and pickers and stops new
// subscriptions. Every subscription must be cancelled first. Archiving an
// archived customer changes nothing and returns changed=false.
func (r *CustomerRepository) Archive(id string, businessID string, entries ...models.AuditLog) (changed bool, err error) {
	err = r.setArchived(id, businessID, true, &changed, entries)
	return changed, err
}

// Restore makes an archived customer visible again. Restoring a customer that
// is not archived changes nothing and returns changed=false.
func (r *CustomerRepository) Restore(id string, businessID string, entries ...models.AuditLog) (changed bool, err error) {
	err = r.setArchived(id, businessID, false, &changed, entries)
	return changed, err
}

func (r *CustomerRepository) setArchived(id, businessID string, archive bool, changed *bool, entries []models.AuditLog) error {
	tx, err := r.db.Beginx()
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()
	if err = lockCustomer(tx, id, businessID); err != nil {
		return err
	}
	if archive {
		var running bool
		if err = tx.Get(&running, `SELECT EXISTS(SELECT 1 FROM subscriptions WHERE customer_id = $1 AND status <> 'cancelled')`, id); err != nil {
			return fmt.Errorf("check running subscriptions: %w", err)
		}
		if running {
			return ErrHasRunningSubscriptions
		}
	}
	query := `UPDATE customers SET archived_at = NOW() WHERE id = $1 AND business_id = $2 AND archived_at IS NULL`
	if !archive {
		query = `UPDATE customers SET archived_at = NULL WHERE id = $1 AND business_id = $2 AND archived_at IS NOT NULL`
	}
	res, err := tx.Exec(query, id, businessID)
	if err != nil {
		return fmt.Errorf("archive customer: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return nil
	}
	*changed = true
	if err = audit.RecordAll(context.Background(), tx, id, entries); err != nil {
		return err
	}
	return tx.Commit()
}

// lockCustomer locks the customer row for the rest of the transaction, so a
// subscription created at the same time (which takes a share lock on the
// customer) is seen by the checks that follow. Missing customer: ErrNotFound.
func lockCustomer(q audit.Execer, id, businessID string) error {
	var found string
	err := q.Get(&found, `SELECT id FROM customers WHERE id = $1 AND business_id = $2 FOR UPDATE`, id, businessID)
	if errors.Is(err, sql.ErrNoRows) {
		return utils.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("lock customer: %w", err)
	}
	return nil
}
