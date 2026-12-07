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
	plan, _, err := s.create(businessID, req, false, actorID)
	return plan, err
}

// CreatePending creates a plan that cannot be sold until an admin approves
// it, and files its approval request in the same transaction. Used when
// sales creates a plan.
func (s *PlanService) CreatePending(businessID string, req models.CreatePlanRequest, actorID string) (*models.Plan, *models.PricingApproval, error) {
	return s.create(businessID, req, true, actorID)
}

func (s *PlanService) create(businessID string, req models.CreatePlanRequest, pending bool, actorID string) (*models.Plan, *models.PricingApproval, error) {
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return nil, nil, fmt.Errorf("%w: nama wajib diisi", utils.ErrBadRequest)
	}
	if !utils.IsID(req.ProductID) {
		return nil, nil, utils.ErrBadRequest
	}
	if !utils.WholeRupiah(req.Price) {
		return nil, nil, utils.ErrPrice
	}
	if req.BillingCycle != "monthly" && req.BillingCycle != "yearly" {
		return nil, nil, errBillingCycle
	}
	if req.TrialDays < 0 {
		return nil, nil, errTrialDays
	}
	if len(req.Name) > 100 {
		return nil, nil, fmt.Errorf("%w: nama maksimal 100 karakter", utils.ErrBadRequest)
	}

	product, err := s.productRepo.FindByIDAndBusinessID(req.ProductID, businessID)
	if err != nil {
		return nil, nil, err
	}
	if product == nil {
		return nil, nil, utils.ErrNotFound
	}

	plan := &models.Plan{
		ProductID:    req.ProductID,
		Name:         req.Name,
		Price:        req.Price,
		BillingCycle: req.BillingCycle,
		TrialDays:    req.TrialDays,
		Meta:         req.Meta,
	}

	entries := []models.AuditLog{audit.Entry(businessID, actorID, "create_plan", "plan", "", nil, models.JSONMap{"name": plan.Name})}
	var approval *models.PricingApproval
	var then func(q audit.Execer, id string) error
	if pending {
		plan.ApprovalStatus = models.ApprovalPending
		approval, then, err = newItemRequest(businessID, models.PricingEntityPlan, plan.Name, plan.PricingOf(), actorID)
		if err != nil {
			return nil, nil, err
		}
		entries = append(entries, audit.Entry(businessID, actorID, "request_pricing_change", "plan", "", nil,
			models.JSONMap{"kind": models.PricingChangeCreate, "label": plan.Name, "after": plan.PricingOf()}))
	}
	if err = s.planRepo.CreateThen(plan, then, entries...); err != nil {
		return nil, nil, err
	}
	return plan, approval, nil
}

func (s *PlanService) Update(id string, businessID string, req models.UpdatePlanRequest, actorID string) (*models.Plan, error) {
	plan, err := s.planRepo.FindByIDAndBusinessID(id, businessID)
	if err != nil {
		return nil, err
	}
	if plan == nil {
		return nil, utils.ErrNotFound
	}
	if plan.ApprovalStatus == models.ApprovalRejected {
		return nil, ErrRejected
	}
	before := plan.Name

	if req.Name != "" {
		req.Name = strings.TrimSpace(req.Name)
		if req.Name == "" || len(req.Name) > 100 {
			return nil, fmt.Errorf("%w: nama plan tidak valid", utils.ErrBadRequest)
		}
		plan.Name = req.Name
	}
	// 0 leaves the price as it is. Only a new price must follow the rules: a
	// plan saved before them (with cents) can still be renamed.
	if req.Price != 0 && req.Price != plan.Price {
		if !utils.WholeRupiah(req.Price) {
			return nil, utils.ErrPrice
		}
		plan.Price = req.Price
	}
	if req.BillingCycle != "" {
		if req.BillingCycle != "monthly" && req.BillingCycle != "yearly" {
			return nil, errBillingCycle
		}
		plan.BillingCycle = req.BillingCycle
	}
	if req.TrialDays != nil {
		if *req.TrialDays < 0 {
			return nil, errTrialDays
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

var (
	errBillingCycle = fmt.Errorf("%w: siklus tagihan harus bulanan atau tahunan", utils.ErrBadRequest)
	errTrialDays    = fmt.Errorf("%w: masa trial tidak boleh negatif", utils.ErrBadRequest)
)
