package subscription

import (
	"fmt"
	"strings"
	"time"

	"pay-langgan/internal/database"
	"pay-langgan/internal/models"
	"pay-langgan/internal/repositories/audit"
	billingrepo "pay-langgan/internal/repositories/billing"
	"pay-langgan/internal/repositories/catalog"
	"pay-langgan/internal/repositories/coupon"
	"pay-langgan/internal/repositories/customer"
	"pay-langgan/internal/repositories/subscription"
	billingsvc "pay-langgan/internal/services/billing"
	"pay-langgan/internal/utils"
)

type SubscriptionService struct {
	db           *database.DB
	subRepo      *subscription.SubscriptionRepository
	subAddOnRepo *subscription.SubscriptionAddOnRepository
	subCpnRepo   *subscription.SubscriptionCouponRepository
	auditLogRepo *audit.AuditLogRepository
	planRepo     *catalog.PlanRepository
	productRepo  *catalog.ProductRepository
	serviceRepo  *catalog.ServiceRepository
	addOnRepo    *catalog.AddOnRepository
	couponRepo   *coupon.CouponRepository
	customerRepo *customer.CustomerRepository
	invoiceRepo  *billingrepo.InvoiceRepository
}

func NewSubscriptionService(
	db *database.DB,
	subRepo *subscription.SubscriptionRepository,
	subAddOnRepo *subscription.SubscriptionAddOnRepository,
	subCpnRepo *subscription.SubscriptionCouponRepository,
	auditLogRepo *audit.AuditLogRepository,
	planRepo *catalog.PlanRepository,
	productRepo *catalog.ProductRepository,
	serviceRepo *catalog.ServiceRepository,
	addOnRepo *catalog.AddOnRepository,
	couponRepo *coupon.CouponRepository,
	customerRepo *customer.CustomerRepository,
	invoiceRepos ...*billingrepo.InvoiceRepository,
) *SubscriptionService {
	invoiceRepo := billingrepo.NewInvoiceRepository(db)
	if len(invoiceRepos) > 0 && invoiceRepos[0] != nil {
		invoiceRepo = invoiceRepos[0]
	}
	return &SubscriptionService{
		db:           db,
		subRepo:      subRepo,
		subAddOnRepo: subAddOnRepo,
		subCpnRepo:   subCpnRepo,
		auditLogRepo: auditLogRepo,
		planRepo:     planRepo,
		productRepo:  productRepo,
		serviceRepo:  serviceRepo,
		addOnRepo:    addOnRepo,
		couponRepo:   couponRepo,
		customerRepo: customerRepo,
		invoiceRepo:  invoiceRepo,
	}
}

func (s *SubscriptionService) List(businessID string, page, limit int, status, search string) ([]models.Subscription, int, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 10
	}
	return s.subRepo.FindAllByBusinessID(businessID, page, limit, status, search)
}

func (s *SubscriptionService) GetDetail(id string, businessID string) (*models.SubscriptionDetailResponse, error) {
	sub, err := s.subRepo.FindByIDAndBusinessID(id, businessID)
	if err != nil {
		return nil, err
	}
	if sub == nil {
		return nil, utils.ErrNotFound
	}

	return s.buildDetailResponse(sub, businessID)
}

func (s *SubscriptionService) Create(businessID string, userID string, req models.CreateSubscriptionRequest) (*models.SubscriptionDetailResponse, error) {
	req.CouponCode = strings.TrimSpace(req.CouponCode)
	if !utils.IsID(req.CustomerID) || !utils.IsID(req.PlanID) {
		return nil, utils.ErrBadRequest
	}
	for _, addOn := range req.AddOns {
		if !utils.IsID(addOn.AddOnID) || addOn.Quantity < 1 {
			return nil, utils.ErrBadRequest
		}
	}

	cust, err := s.customerRepo.FindByIDAndBusinessID(req.CustomerID, businessID)
	if err != nil {
		return nil, err
	}
	if cust == nil {
		return nil, utils.ErrNotFound
	}
	if cust.ArchivedAt != nil {
		return nil, customer.ErrArchived
	}

	plan, err := s.planRepo.FindByIDAndBusinessID(req.PlanID, businessID)
	if err != nil {
		return nil, err
	}
	if plan == nil {
		return nil, utils.ErrNotFound
	}
	offer, err := loadPlanOffer(s.db, s.addOnRepo, plan, businessID)
	if err != nil {
		return nil, err
	}
	if req.AddOns, err = offer.resolve(req.AddOns, plan.BillingCycle); err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	schedule, err := initialBillingSchedule(now, plan.BillingCycle, plan.TrialDays)
	if err != nil {
		return nil, fmt.Errorf("initial billing schedule: %w", err)
	}
	sub := &models.Subscription{
		CustomerID:      req.CustomerID,
		PlanID:          req.PlanID,
		StartDate:       now,
		Meta:            req.Meta,
		Status:          schedule.status,
		TrialEndsAt:     schedule.trialEndsAt,
		NextBillingDate: &schedule.nextBillingDate,
	}
	sub.BillingAnchor = &now
	if schedule.trialEndsAt != nil {
		sub.BillingAnchor = schedule.trialEndsAt
	}
	sub.BillingCycle = &plan.BillingCycle

	tx, err := s.db.Beginx()
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	// The share lock makes a concurrent archive wait for this subscription and
	// then refuse, and catches an archive that committed after the check above.
	var archived bool
	if err := tx.Get(&archived, `SELECT archived_at IS NOT NULL FROM customers WHERE id = $1 AND business_id = $2 FOR SHARE`, req.CustomerID, businessID); err != nil {
		return nil, fmt.Errorf("lock customer: %w", err)
	}
	if archived {
		return nil, customer.ErrArchived
	}

	if err := s.subRepo.Create(tx, sub); err != nil {
		return nil, fmt.Errorf("create subscription: %w", err)
	}

	for _, a := range req.AddOns {
		item := &models.SubscriptionAddOn{
			SubscriptionID: sub.ID,
			AddOnID:        a.AddOnID,
			Quantity:       a.Quantity,
		}
		if err := s.subAddOnRepo.Upsert(tx, item); err != nil {
			return nil, fmt.Errorf("upsert add-on %s: %w", a.AddOnID, err)
		}
	}

	if req.CouponCode != "" {
		coup, err := s.couponRepo.FindByCode(businessID, req.CouponCode)
		if err != nil {
			return nil, fmt.Errorf("find coupon: %w", err)
		}
		if coup == nil {
			return nil, fmt.Errorf("kupon %s tidak ditemukan", req.CouponCode)
		}
		if err := coup.Usable(time.Now()); err != nil {
			return nil, err
		}

		subCpn := &models.SubscriptionCoupon{
			SubscriptionID: sub.ID,
			CouponID:       coup.ID,
		}
		if err := s.subCpnRepo.Apply(tx, subCpn); err != nil {
			return nil, fmt.Errorf("apply coupon: %w", err)
		}

		if err := s.couponRepo.IncrementUsageTx(tx, coup.ID, businessID); err != nil {
			return nil, fmt.Errorf("update coupon usage: %w", err)
		}
	}

	if schedule.invoiceDueDate != nil {
		invoice, err := billingsvc.IssueInvoice(tx, s.invoiceRepo, sub.ID, now, schedule.nextBillingDate, plan.BillingCycle, true)
		if err != nil {
			return nil, fmt.Errorf("create initial invoice: %w", err)
		}
		if invoice.Status == "paid" {
			sub.Status = "active"
		}
	}

	label, err := subscriptionAuditLabel(tx, sub.ID)
	if err != nil {
		return nil, err
	}
	entityID := fmt.Sprintf("%s", sub.ID)
	auditLog := &models.AuditLog{
		BusinessID: businessID,
		UserID:     &userID,
		Action:     "create_subscription",
		EntityType: "subscription",
		EntityID:   &entityID,
		NewValue:   label,
	}
	if err := s.auditLogRepo.Create(tx, auditLog); err != nil {
		return nil, fmt.Errorf("create audit log: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit tx: %w", err)
	}

	return s.buildDetailResponse(sub, businessID)
}
