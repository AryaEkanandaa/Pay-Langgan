package catalog

import (
	"fmt"
	"pay-langgan/internal/models"
	"pay-langgan/internal/repositories/audit"
	"pay-langgan/internal/repositories/catalog"
	"pay-langgan/internal/utils"
	"strings"
)

type ServiceService struct {
	serviceRepo *catalog.ServiceRepository
}

func NewServiceService(serviceRepo *catalog.ServiceRepository) *ServiceService {
	return &ServiceService{serviceRepo: serviceRepo}
}

func (s *ServiceService) GetAll(businessID string, page, limit int, search string) ([]models.Service, int, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 10
	}
	return s.serviceRepo.FindAllByBusinessID(businessID, page, limit, search)
}

func (s *ServiceService) GetByID(id string, businessID string) (*models.Service, error) {
	service, err := s.serviceRepo.FindByIDAndBusinessID(id, businessID)
	if err != nil {
		return nil, err
	}
	if service == nil {
		return nil, utils.ErrNotFound
	}
	return service, nil
}

func (s *ServiceService) Create(businessID string, req models.CreateServiceRequest, actorID string) (*models.Service, error) {
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return nil, fmt.Errorf("%w: name is required", utils.ErrBadRequest)
	}
	if len(req.Name) > 100 {
		return nil, fmt.Errorf("%w: name must be at most 100 characters", utils.ErrBadRequest)
	}

	service := &models.Service{
		BusinessID:  businessID,
		Name:        req.Name,
		Description: req.Description,
		Meta:        req.Meta,
	}

	err := s.serviceRepo.Create(service, audit.Entry(businessID, actorID, "create_service", "service", "", nil, models.JSONMap{"name": service.Name}))
	if err != nil {
		return nil, err
	}
	return service, nil
}

func (s *ServiceService) Update(id string, businessID string, req models.UpdateServiceRequest, actorID string) (*models.Service, error) {
	service, err := s.serviceRepo.FindByIDAndBusinessID(id, businessID)
	if err != nil {
		return nil, err
	}
	if service == nil {
		return nil, utils.ErrNotFound
	}
	before := service.Name

	if req.Name != "" {
		req.Name = strings.TrimSpace(req.Name)
		if req.Name == "" {
			return nil, fmt.Errorf("%w: name cannot be blank", utils.ErrBadRequest)
		}
		if len(req.Name) > 100 {
			return nil, fmt.Errorf("%w: name must be at most 100 characters", utils.ErrBadRequest)
		}
		service.Name = req.Name
	}
	service.Description = req.Description
	if req.Meta != nil {
		service.Meta = req.Meta
	}

	err = s.serviceRepo.Update(service, audit.Entry(businessID, actorID, "update_service", "service", service.ID, models.JSONMap{"name": before}, models.JSONMap{"name": service.Name}))
	if err != nil {
		return nil, err
	}
	return service, nil
}

func (s *ServiceService) Delete(id string, businessID string, actorID string) error {
	service, err := s.serviceRepo.FindByIDAndBusinessID(id, businessID)
	if err != nil {
		return err
	}
	if service == nil {
		return utils.ErrNotFound
	}

	return s.serviceRepo.DeleteByIDAndBusinessID(id, businessID, audit.Entry(businessID, actorID, "delete_service", "service", id, models.JSONMap{"name": service.Name}, nil))
}
