package catalog

import (
	"fmt"
	"pay-langgan/internal/models"
	"pay-langgan/internal/repositories/audit"
	"pay-langgan/internal/repositories/catalog"
	"pay-langgan/internal/utils"
	"strings"
)

type AddOnService struct {
	addOnRepo   *catalog.AddOnRepository
	productRepo *catalog.ProductRepository
	serviceRepo *catalog.ServiceRepository
}

func NewAddOnService(addOnRepo *catalog.AddOnRepository, productRepo *catalog.ProductRepository, serviceRepo *catalog.ServiceRepository) *AddOnService {
	return &AddOnService{
		addOnRepo:   addOnRepo,
		productRepo: productRepo,
		serviceRepo: serviceRepo,
	}
}

func (s *AddOnService) GetAll(businessID string, page, limit int, search string) ([]models.AddOn, int, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 10
	}
	return s.addOnRepo.FindAllByBusinessID(businessID, page, limit, search)
}

func (s *AddOnService) GetByID(id string, businessID string) (*models.AddOn, error) {
	addOn, err := s.addOnRepo.FindByIDAndBusinessID(id, businessID)
	if err != nil {
		return nil, err
	}
	if addOn == nil {
		return nil, utils.ErrNotFound
	}
	return addOn, nil
}

func (s *AddOnService) Create(businessID string, req models.CreateAddOnRequest, actorID string) (*models.AddOn, error) {
	addOn, _, err := s.create(businessID, req, false, actorID)
	return addOn, err
}

// CreatePending creates an add-on that cannot be sold until an admin
// approves it, and files its approval request in the same transaction. Used
// when sales creates an add-on.
func (s *AddOnService) CreatePending(businessID string, req models.CreateAddOnRequest, actorID string) (*models.AddOn, *models.PricingApproval, error) {
	return s.create(businessID, req, true, actorID)
}

func (s *AddOnService) create(businessID string, req models.CreateAddOnRequest, pending bool, actorID string) (*models.AddOn, *models.PricingApproval, error) {
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return nil, nil, fmt.Errorf("%w: name is required", utils.ErrBadRequest)
	}
	if !utils.WholeRupiah(req.Price) {
		return nil, nil, utils.ErrPrice
	}
	if req.BillingCycle != "monthly" && req.BillingCycle != "yearly" {
		return nil, nil, utils.ErrBadRequest
	}
	if len(req.Name) > 100 {
		return nil, nil, fmt.Errorf("%w: name must be at most 100 characters", utils.ErrBadRequest)
	}
	if req.Attachment == "" {
		req.Attachment = models.AttachmentOptional
	}
	if !models.IsAttachment(req.Attachment) {
		return nil, nil, fmt.Errorf("%w: invalid attachment", utils.ErrBadRequest)
	}

	// The add-on belongs to a service. A product, when given, decides the
	// service and receives the add-on right away.
	var attachments []models.AddOnAttachment
	serviceID := req.ServiceID
	if req.ProductID != "" {
		if !utils.IsID(req.ProductID) {
			return nil, nil, utils.ErrBadRequest
		}
		product, err := s.productRepo.FindByIDAndBusinessID(req.ProductID, businessID)
		if err != nil {
			return nil, nil, err
		}
		if product == nil {
			return nil, nil, utils.ErrNotFound
		}
		if serviceID != "" && serviceID != product.ServiceID {
			return nil, nil, fmt.Errorf("%w: product belongs to another service", utils.ErrBadRequest)
		}
		serviceID = product.ServiceID
		attachments = append(attachments, models.AddOnAttachment{ProductID: product.ID, Attachment: req.Attachment})
	}
	if !utils.IsID(serviceID) {
		return nil, nil, fmt.Errorf("%w: service_id is required", utils.ErrBadRequest)
	}
	service, err := s.serviceRepo.FindByIDAndBusinessID(serviceID, businessID)
	if err != nil {
		return nil, nil, err
	}
	if service == nil {
		return nil, nil, utils.ErrNotFound
	}

	addOn := &models.AddOn{
		VisibleInCheckout: true,
		ServiceID:         serviceID,
		Name:              req.Name,
		Price:             req.Price,
		BillingCycle:      req.BillingCycle,
		Meta:              req.Meta,
	}

	if req.VisibleInCheckout != nil {
		addOn.VisibleInCheckout = *req.VisibleInCheckout
	}
	entries := []models.AuditLog{audit.Entry(businessID, actorID, "create_add_on", "add_on", "", nil, models.JSONMap{"name": addOn.Name})}
	var approval *models.PricingApproval
	var then func(q audit.Execer, id string) error
	if pending {
		addOn.ApprovalStatus = models.ApprovalPending
		approval, then, err = newItemRequest(businessID, models.PricingEntityAddOn, addOn.Name, addOn.PricingOf(), actorID)
		if err != nil {
			return nil, nil, err
		}
		entries = append(entries, audit.Entry(businessID, actorID, "request_pricing_change", "add_on", "", nil,
			models.JSONMap{"kind": models.PricingChangeCreate, "label": addOn.Name, "after": addOn.PricingOf()}))
	}
	if err = s.addOnRepo.CreateThen(addOn, attachments, then, entries...); err != nil {
		return nil, nil, err
	}
	return addOn, approval, nil
}

func (s *AddOnService) Update(id string, businessID string, req models.UpdateAddOnRequest, actorID string) (*models.AddOn, error) {
	addOn, err := s.addOnRepo.FindByIDAndBusinessID(id, businessID)
	if err != nil {
		return nil, err
	}
	if addOn == nil {
		return nil, utils.ErrNotFound
	}
	if addOn.ApprovalStatus == models.ApprovalRejected {
		return nil, ErrRejected
	}
	before := addOn.Name

	if req.Name != "" {
		req.Name = strings.TrimSpace(req.Name)
		if req.Name == "" || len(req.Name) > 100 {
			return nil, fmt.Errorf("%w: invalid add-on name", utils.ErrBadRequest)
		}
		addOn.Name = req.Name
	}
	// 0 leaves the price as it is. Only a new price must follow the rules: an
	// add-on saved before them (with cents) can still be renamed.
	if req.Price != 0 && req.Price != addOn.Price {
		if !utils.WholeRupiah(req.Price) {
			return nil, utils.ErrPrice
		}
		addOn.Price = req.Price
	}
	if req.BillingCycle != "" {
		if req.BillingCycle != "monthly" && req.BillingCycle != "yearly" {
			return nil, utils.ErrBadRequest
		}
		addOn.BillingCycle = req.BillingCycle
	}
	if req.Meta != nil {
		addOn.Meta = req.Meta
	}

	if req.VisibleInCheckout != nil {
		addOn.VisibleInCheckout = *req.VisibleInCheckout
	}
	err = s.addOnRepo.Update(addOn, audit.Entry(businessID, actorID, "update_add_on", "add_on", addOn.ID, models.JSONMap{"name": before}, models.JSONMap{"name": addOn.Name}))
	if err != nil {
		return nil, err
	}
	return addOn, nil
}

func (s *AddOnService) Delete(id string, businessID string, actorID string) error {
	addOn, err := s.addOnRepo.FindByIDAndBusinessID(id, businessID)
	if err != nil {
		return err
	}
	if addOn == nil {
		return utils.ErrNotFound
	}

	return s.addOnRepo.DeleteByIDAndBusinessID(id, businessID, audit.Entry(businessID, actorID, "delete_add_on", "add_on", id, models.JSONMap{"name": addOn.Name}, nil))
}

// SetArchived archives (archived=true) or restores an add-on. Archived add-ons
// stay on existing subscriptions but are no longer offered.
func (s *AddOnService) SetArchived(id string, businessID string, archived bool, actorID string) (*models.AddOn, error) {
	addOn, err := s.GetByID(id, businessID)
	if err != nil {
		return nil, err
	}
	action := "archive_add_on"
	if !archived {
		action = "restore_add_on"
	}
	if err = s.addOnRepo.SetArchived(id, archived, audit.Entry(businessID, actorID, action, "add_on", id, nil, models.JSONMap{"name": addOn.Name})); err != nil {
		return nil, err
	}
	return s.GetByID(id, businessID)
}

// Attach attaches an add-on to a product of the same service, or changes how it is attached.
func (s *AddOnService) Attach(productID, addOnID, businessID, attachment, actorID string) (*models.AddOn, error) {
	if !models.IsAttachment(attachment) {
		return nil, fmt.Errorf("%w: invalid attachment", utils.ErrBadRequest)
	}
	addOn, product, err := s.pair(productID, addOnID, businessID)
	if err != nil {
		return nil, err
	}
	if addOn.ServiceID != product.ServiceID {
		return nil, fmt.Errorf("%w: add-on and product belong to different services", utils.ErrBadRequest)
	}
	entry := audit.Entry(businessID, actorID, "attach_add_on", "product", product.ID, nil, models.JSONMap{"name": product.Name, "add_on": addOn.Name, "attachment": attachment})
	if err = s.addOnRepo.Attach(product.ID, addOn.ID, attachment, entry); err != nil {
		return nil, err
	}
	return s.GetByID(addOn.ID, businessID)
}

// Detach removes an add-on from a product. Subscriptions that already carry it keep it.
func (s *AddOnService) Detach(productID, addOnID, businessID, actorID string) (*models.AddOn, error) {
	addOn, product, err := s.pair(productID, addOnID, businessID)
	if err != nil {
		return nil, err
	}
	entry := audit.Entry(businessID, actorID, "detach_add_on", "product", product.ID, models.JSONMap{"name": product.Name, "add_on": addOn.Name}, nil)
	removed, err := s.addOnRepo.Detach(product.ID, addOn.ID, entry)
	if err != nil {
		return nil, err
	}
	if !removed {
		return nil, utils.ErrNotFound
	}
	return s.GetByID(addOn.ID, businessID)
}

func (s *AddOnService) pair(productID, addOnID, businessID string) (*models.AddOn, *models.Product, error) {
	addOn, err := s.GetByID(addOnID, businessID)
	if err != nil {
		return nil, nil, err
	}
	product, err := s.productRepo.FindByIDAndBusinessID(productID, businessID)
	if err != nil {
		return nil, nil, err
	}
	if product == nil {
		return nil, nil, utils.ErrNotFound
	}
	return addOn, product, nil
}
