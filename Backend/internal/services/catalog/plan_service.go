package catalog

import (
	"fmt"
	"pay-langgan/internal/models"
	"pay-langgan/internal/repositories/audit"
	"pay-langgan/internal/repositories/catalog"
	"pay-langgan/internal/utils"
	"strings"
)

type PlanService struct {
	planRepo    *catalog.PlanRepository
	productRepo *catalog.ProductRepository
}

func NewPlanService(planRepo *catalog.PlanRepository, productRepo *catalog.ProductRepository) *PlanService {
	return &PlanService{
		planRepo:    planRepo,
		productRepo: productRepo,
	}
}

func (s *PlanService) GetAll(businessID string, page, limit int, search string) ([]models.Plan, int, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 10
	}
	return s.planRepo.FindAllByBusinessID(businessID, page, limit, search)
}

func (s *PlanService) GetByID(id string, businessID string) (*models.Plan, error) {
	plan, err := s.planRepo.FindByIDAndBusinessID(id, businessID)
	if err != nil {
		return nil, err
	}
	if plan == nil {
		return nil, utils.ErrNotFound
	}
	return plan, nil
}

func (s *PlanService) Create(businessID string, req models.CreatePlanRequest, actorID string) (*models.Plan, error) {
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return nil, fmt.Errorf("%w: name is required", utils.ErrBadRequest)
	}
	if !utils.IsID(req.ProductID) {
		return nil, utils.ErrBadRequest
	}
	if req.Price <= 0 {
		return nil, utils.ErrBadRequest
	}
	if req.BillingCycle != "monthly" && req.BillingCycle != "yearly" {
		return nil, utils.ErrBadRequest
	}
	if req.TrialDays < 0 {
		return nil, utils.ErrBadRequest
	}
	if len(req.Name) > 100 {
		return nil, fmt.Errorf("%w: name must be at most 100 characters", utils.ErrBadRequest)
	}

	product, err := s.productRepo.FindByIDAndBusinessID(req.ProductID, businessID)
	if err != nil {
		return nil, err
	}
	if product == nil {
		return nil, utils.ErrNotFound
	}

	plan := &models.Plan{
		ProductID:    req.ProductID,
		Name:         req.Name,
		Price:        req.Price,
		BillingCycle: req.BillingCycle,
		TrialDays:    req.TrialDays,
		Meta:         req.Meta,
	}

	err = s.planRepo.Create(plan, audit.Entry(businessID, actorID, "create_plan", "plan", "", nil, models.JSONMap{"name": plan.Name}))
	if err != nil {
		return nil, err
	}
	return plan, nil
}

func (s *PlanService) Update(id string, businessID string, req models.UpdatePlanRequest, actorID string) (*models.Plan, error) {
	plan, err := s.planRepo.FindByIDAndBusinessID(id, businessID)
	if err != nil {
		return nil, err
	}
	if plan == nil {
		return nil, utils.ErrNotFound
	}
	before := plan.Name

	if req.Name != "" {
		req.Name = strings.TrimSpace(req.Name)
		if req.Name == "" || len(req.Name) > 100 {
			return nil, fmt.Errorf("%w: invalid plan name", utils.ErrBadRequest)
		}
		plan.Name = req.Name
	}
	if req.Price > 0 {
		plan.Price = req.Price
	}
	if req.BillingCycle != "" {
		if req.BillingCycle != "monthly" && req.BillingCycle != "yearly" {
			return nil, utils.ErrBadRequest
		}
		plan.BillingCycle = req.BillingCycle
	}
	if req.TrialDays != nil {
		if *req.TrialDays < 0 {
			return nil, utils.ErrBadRequest
		}
		plan.TrialDays = *req.TrialDays
	}
	if req.Meta != nil {
		plan.Meta = req.Meta
	}

	err = s.planRepo.Update(plan, audit.Entry(businessID, actorID, "update_plan", "plan", plan.ID, models.JSONMap{"name": before}, models.JSONMap{"name": plan.Name}))
	if err != nil {
		return nil, err
	}
	return plan, nil
}

func (s *PlanService) Delete(id string, businessID string, actorID string) error {
	plan, err := s.planRepo.FindByIDAndBusinessID(id, businessID)
	if err != nil {
		return err
	}
	if plan == nil {
		return utils.ErrNotFound
	}

	return s.planRepo.DeleteByIDAndBusinessID(id, businessID, audit.Entry(businessID, actorID, "delete_plan", "plan", id, models.JSONMap{"name": plan.Name}, nil))
}

// SetArchived archives (archived=true) or restores a plan. Archived plans
// stay on existing subscriptions but cannot be chosen for new ones.
func (s *PlanService) SetArchived(id string, businessID string, archived bool, actorID string) (*models.Plan, error) {
	item, err := s.planRepo.FindByIDAndBusinessID(id, businessID)
	if err != nil {
		return nil, err
	}
	if item == nil {
		return nil, utils.ErrNotFound
	}
	action := "archive_plan"
	if !archived {
		action = "restore_plan"
	}
	if err = s.planRepo.SetArchived(id, archived, audit.Entry(businessID, actorID, action, "plan", id, nil, models.JSONMap{"name": item.Name})); err != nil {
		return nil, err
	}
	return s.planRepo.FindByIDAndBusinessID(id, businessID)
}
