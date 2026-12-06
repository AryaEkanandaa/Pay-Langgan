package customer

import (
	"fmt"
	"pay-langgan/internal/models"
	"pay-langgan/internal/repositories/audit"
	"pay-langgan/internal/repositories/customer"
	"pay-langgan/internal/utils"
	"strings"
)

type CustomerService struct {
	customerRepo *customer.CustomerRepository
}

func NewCustomerService(customerRepo *customer.CustomerRepository) *CustomerService {
	return &CustomerService{customerRepo: customerRepo}
}

// GetAll lists customers. filter.Archived is "" (not archived, the default),
// "only" or "all".
func (s *CustomerService) GetAll(businessID string, page, limit int, filter customer.ListFilter) ([]models.Customer, int, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 10
	}
	status := filter.Status
	if status != "" && status != "active" && status != "trial" && status != "prospect" && status != "inactive" {
		return nil, 0, fmt.Errorf("%w: status pelanggan tidak valid", utils.ErrBadRequest)
	}
	switch filter.Archived {
	case customer.ArchivedExclude, customer.ArchivedOnly, customer.ArchivedAll:
	default:
		return nil, 0, fmt.Errorf("%w: filter arsip tidak valid", utils.ErrBadRequest)
	}
	return s.customerRepo.FindAllByBusinessID(businessID, page, limit, filter)
}

func (s *CustomerService) GetByID(id string, businessID string) (*models.Customer, error) {
	customer, err := s.customerRepo.FindByIDAndBusinessID(id, businessID)
	if err != nil {
		return nil, err
	}
	if customer == nil {
		return nil, utils.ErrNotFound
	}
	return customer, nil
}

func (s *CustomerService) Create(businessID string, req models.CreateCustomerRequest, actorID string) (*models.Customer, error) {
	if req.Email != nil {
		email := strings.ToLower(strings.TrimSpace(*req.Email))
		req.Email = &email
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return nil, fmt.Errorf("%w: name is required", utils.ErrBadRequest)
	}
	if len(req.Name) > 100 {
		return nil, fmt.Errorf("%w: name must be at most 100 characters", utils.ErrBadRequest)
	}

	c := &models.Customer{
		BusinessID: businessID,
		Name:       req.Name,
		Email:      req.Email,
		Contact:    req.Contact,
		Meta:       req.Meta,
	}

	err := s.customerRepo.Create(c, audit.Entry(businessID, actorID, "create_customer", "customer", "", nil, models.JSONMap{"name": c.Name}))
	if err != nil {
		return nil, err
	}
	return c, nil
}

func (s *CustomerService) Update(id string, businessID string, req models.UpdateCustomerRequest, actorID string) (*models.Customer, error) {
	c, err := s.customerRepo.FindByIDAndBusinessID(id, businessID)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, utils.ErrNotFound
	}
	before := c.Name

	if req.Name != "" {
		req.Name = strings.TrimSpace(req.Name)
		if req.Name == "" || len(req.Name) > 100 {
			return nil, fmt.Errorf("%w: invalid customer name", utils.ErrBadRequest)
		}
		c.Name = req.Name
	}
	if req.Email != nil {
		email := strings.ToLower(strings.TrimSpace(*req.Email))
		c.Email = &email
	}
	if req.Contact != nil {
		c.Contact = req.Contact
	}
	if req.Meta != nil {
		c.Meta = req.Meta
	}

	err = s.customerRepo.Update(c, audit.Entry(businessID, actorID, "update_customer", "customer", c.ID, models.JSONMap{"name": before}, models.JSONMap{"name": c.Name}))
	if err != nil {
		return nil, err
	}
	return c, nil
}

// Delete removes a customer without subscriptions. A customer with history
// returns customer.ErrHasHistory (409): archive it instead.
func (s *CustomerService) Delete(id string, businessID string, actorID string) error {
	c, err := s.customerRepo.FindByIDAndBusinessID(id, businessID)
	if err != nil {
		return err
	}
	if c == nil {
		return utils.ErrNotFound
	}

	return s.customerRepo.DeleteByIDAndBusinessID(id, businessID, audit.Entry(businessID, actorID, "delete_customer", "customer", id, models.JSONMap{"name": c.Name}, nil))
}

// Archive hides a customer whose subscriptions are all cancelled. Returns
// customer.ErrHasRunningSubscriptions (409) otherwise. Archiving twice is a
// no-op without a second audit entry.
func (s *CustomerService) Archive(id string, businessID string, actorID string) (*models.Customer, error) {
	return s.setArchived(id, businessID, true, actorID)
}

// Restore makes an archived customer visible and usable again.
func (s *CustomerService) Restore(id string, businessID string, actorID string) (*models.Customer, error) {
	return s.setArchived(id, businessID, false, actorID)
}

func (s *CustomerService) setArchived(id, businessID string, archive bool, actorID string) (*models.Customer, error) {
	c, err := s.customerRepo.FindByIDAndBusinessID(id, businessID)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, utils.ErrNotFound
	}
	action := "restore_customer"
	run := s.customerRepo.Restore
	if archive {
		action = "archive_customer"
		run = s.customerRepo.Archive
	}
	if _, err = run(id, businessID, audit.Entry(businessID, actorID, action, "customer", id, nil, models.JSONMap{"name": c.Name})); err != nil {
		return nil, err
	}
	return s.GetByID(id, businessID)
}
