package audit

import (
	"fmt"
	"strings"
	"time"

	"pay-langgan/internal/models"
	auditrepo "pay-langgan/internal/repositories/audit"
	"pay-langgan/internal/utils"
)

// Actions lists every action the activity page can filter on.
var Actions = map[string]bool{
	"create_customer": true, "update_customer": true, "delete_customer": true,
	"archive_customer": true, "restore_customer": true,
	"create_subscription": true, "cancel_subscription": true, "pause_subscription": true, "resume_subscription": true,
	"add_subscription_add_on": true, "remove_subscription_add_on": true,
	"apply_subscription_coupon": true, "remove_subscription_coupon": true,
	"request_subscription_cancel": true, "approve_subscription_cancel": true, "reject_subscription_cancel": true,
	"mark_invoice_paid": true,
	"create_service":    true, "update_service": true, "delete_service": true,
	"create_product": true, "update_product": true, "delete_product": true,
	"create_plan": true, "update_plan": true, "delete_plan": true,
	"create_add_on": true, "update_add_on": true, "delete_add_on": true,
	"archive_product": true, "restore_product": true, "archive_plan": true, "restore_plan": true,
	"archive_add_on": true, "restore_add_on": true, "attach_add_on": true, "detach_add_on": true,
	"create_coupon": true, "update_coupon": true, "delete_coupon": true,
	"request_pricing_change": true, "approve_pricing_change": true, "reject_pricing_change": true,
	"change_user_role": true, "deactivate_user": true,
	"update_payment_gateway": true, "delete_payment_gateway": true,
	"resume_platform_auto_renew": true, "cancel_platform_auto_renew": true,
	"reconsent_platform_auto_renew": true, "platform_trial_started": true, "platform_trial_ended": true,
	"platform_account_inactive": true, "void_platform_invoice": true,
	"renew_subscription": true, "set_autopay": true, "customer_consented_autopay": true,
	"autopay_outside_consent": true,
	"queue_invoice_email":     true, "retry_customer_email": true, "update_email_reminders": true,
	"customer_unsubscribed_reminders": true, "remove_email_suppression": true,
	"update_business_logo": true, "remove_business_logo": true,
}

// PlatformActions lists the Super Admin actions recorded in platform_audit_logs.
var PlatformActions = map[string]bool{
	"suspend_business": true, "reactivate_business": true,
	"mark_platform_invoice_paid": true, "extend_platform_subscription": true,
	"resolve_platform_charge": true, "platform_duplicate_payment": true,
	"create_super_admin": true, "deactivate_super_admin": true,
	"update_platform_plan":             true,
	"update_platform_invoice_settings": true,
	"update_platform_logo":             true,
	"remove_platform_logo":             true,
	"update_platform_gateway":          true,
	"remove_platform_gateway":          true,
}

type Service struct {
	repo *auditrepo.AuditLogRepository
}

func NewService(repo *auditrepo.AuditLogRepository) *Service {
	return &Service{repo: repo}
}

// Query is the raw filter from the request. Dates are YYYY-MM-DD in the
// business's time zone and both ends are inclusive.
type Query struct {
	UserID  string
	Actions string
	From    string
	To      string
	Page    int
	Limit   int
}

func (s *Service) List(businessID string, q Query) ([]models.AuditLogEntry, int, models.AuditLogFilter, error) {
	filter := models.AuditLogFilter{Page: q.Page, Limit: q.Limit}
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.Limit < 1 || filter.Limit > 100 {
		filter.Limit = 20
	}
	if q.UserID != "" {
		id, err := utils.ParseID(q.UserID)
		if err != nil {
			return nil, 0, filter, fmt.Errorf("%w: anggota tidak valid", utils.ErrBadRequest)
		}
		filter.UserID = id
	}
	for _, action := range strings.Split(q.Actions, ",") {
		action = strings.TrimSpace(action)
		if action == "" {
			continue
		}
		if !Actions[action] {
			return nil, 0, filter, fmt.Errorf("%w: jenis aksi tidak valid", utils.ErrBadRequest)
		}
		filter.Actions = append(filter.Actions, action)
	}
	if q.From != "" || q.To != "" {
		zone, err := s.repo.BusinessTimezone(businessID)
		if err != nil {
			return nil, 0, filter, err
		}
		location, err := time.LoadLocation(zone)
		if err != nil {
			location = time.FixedZone("WITA", 8*60*60)
		}
		if q.From != "" {
			day, err := time.ParseInLocation("2006-01-02", q.From, location)
			if err != nil {
				return nil, 0, filter, fmt.Errorf("%w: tanggal awal tidak valid", utils.ErrBadRequest)
			}
			filter.From = &day
		}
		if q.To != "" {
			day, err := time.ParseInLocation("2006-01-02", q.To, location)
			if err != nil {
				return nil, 0, filter, fmt.Errorf("%w: tanggal akhir tidak valid", utils.ErrBadRequest)
			}
			end := day.AddDate(0, 0, 1)
			filter.To = &end
		}
		if filter.From != nil && filter.To != nil && !filter.From.Before(*filter.To) {
			return nil, 0, filter, fmt.Errorf("%w: tanggal awal harus sebelum tanggal akhir", utils.ErrBadRequest)
		}
	}
	entries, total, err := s.repo.List(businessID, filter)
	return entries, total, filter, err
}
