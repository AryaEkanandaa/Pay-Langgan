package catalog

import (
	"fmt"
	"pay-langgan/internal/models"
	"pay-langgan/internal/repositories/audit"
	"pay-langgan/internal/repositories/catalog"
	"pay-langgan/internal/utils"
	"strings"
)

type ProductService struct {
	productRepo *catalog.ProductRepository
	serviceRepo *catalog.ServiceRepository
}

func NewProductService(productRepo *catalog.ProductRepository, serviceRepo *catalog.ServiceRepository) *ProductService {
	return &ProductService{
		productRepo: productRepo,
		serviceRepo: serviceRepo,
	}
}

func (s *ProductService) GetAll(businessID string, page, limit int, search string) ([]models.Product, int, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 10
	}
	return s.productRepo.FindAllByBusinessID(businessID, page, limit, search)
}

func (s *ProductService) GetByID(id string, businessID string) (*models.Product, error) {
	product, err := s.productRepo.FindByIDAndBusinessID(id, businessID)
	if err != nil {
		return nil, err
	}
	if product == nil {
		return nil, utils.ErrNotFound
	}
	return product, nil
}

func (s *ProductService) Create(businessID string, req models.CreateProductRequest, actorID string) (*models.Product, error) {
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return nil, fmt.Errorf("%w: nama wajib diisi", utils.ErrBadRequest)
	}
	if !utils.IsID(req.ServiceID) {
		return nil, utils.ErrBadRequest
	}
	if len(req.Name) > 100 || !validProductStatus(req.Status) {
		return nil, fmt.Errorf("%w: data produk tidak valid", utils.ErrBadRequest)
	}

	service, err := s.serviceRepo.FindByIDAndBusinessID(req.ServiceID, businessID)
	if err != nil {
		return nil, err
	}
	if service == nil {
		return nil, utils.ErrNotFound
	}

	status := req.Status
	if status == "" {
		status = "active"
	}

	product := &models.Product{
		ServiceID:   req.ServiceID,
		Name:        req.Name,
		Description: req.Description,
		Status:      status,
		Meta:        req.Meta,
	}

	err = s.productRepo.Create(product, audit.Entry(businessID, actorID, "create_product", "product", "", nil, models.JSONMap{"name": product.Name}))
	if err != nil {
		return nil, err
	}
	return product, nil
}

func (s *ProductService) Update(id string, businessID string, req models.UpdateProductRequest, actorID string) (*models.Product, error) {
	product, err := s.productRepo.FindByIDAndBusinessID(id, businessID)
	if err != nil {
		return nil, err
	}
	if product == nil {
		return nil, utils.ErrNotFound
	}
	before := product.Name

	if req.Name != "" {
		req.Name = strings.TrimSpace(req.Name)
		if req.Name == "" || len(req.Name) > 100 {
			return nil, fmt.Errorf("%w: nama produk tidak valid", utils.ErrBadRequest)
		}
		product.Name = req.Name
	}
	product.Description = req.Description
	if req.Status != "" {
		if !validProductStatus(req.Status) {
			return nil, fmt.Errorf("%w: status produk tidak valid", utils.ErrBadRequest)
		}
		product.Status = req.Status
	}
	if req.Meta != nil {
		product.Meta = req.Meta
	}

	err = s.productRepo.Update(product, audit.Entry(businessID, actorID, "update_product", "product", product.ID, models.JSONMap{"name": before}, models.JSONMap{"name": product.Name}))
	if err != nil {
		return nil, err
	}
	return product, nil
}

func validProductStatus(status string) bool {
	return status == "" || status == "active" || status == "inactive" || status == "archived"
}

func (s *ProductService) Delete(id string, businessID string, actorID string) error {
	product, err := s.productRepo.FindByIDAndBusinessID(id, businessID)
	if err != nil {
		return err
	}
	if product == nil {
		return utils.ErrNotFound
	}

	return s.productRepo.DeleteByIDAndBusinessID(id, businessID, audit.Entry(businessID, actorID, "delete_product", "product", id, models.JSONMap{"name": product.Name}, nil))
}

// SetArchived archives (archived=true) or restores a product. Archived products
// stay on existing subscriptions but cannot be chosen for new ones.
func (s *ProductService) SetArchived(id string, businessID string, archived bool, actorID string) (*models.Product, error) {
	item, err := s.productRepo.FindByIDAndBusinessID(id, businessID)
	if err != nil {
		return nil, err
	}
	if item == nil {
		return nil, utils.ErrNotFound
	}
	action := "archive_product"
	if !archived {
		action = "restore_product"
	}
	if err = s.productRepo.SetArchived(id, archived, audit.Entry(businessID, actorID, action, "product", id, nil, models.JSONMap{"name": item.Name})); err != nil {
		return nil, err
	}
	return s.productRepo.FindByIDAndBusinessID(id, businessID)
}
