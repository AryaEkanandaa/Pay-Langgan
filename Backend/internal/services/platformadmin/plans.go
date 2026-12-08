package platformadmin

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"pay-langgan/internal/models"
	"pay-langgan/internal/repositories/audit"
	"pay-langgan/internal/services/platformbilling"
	"pay-langgan/internal/utils"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

// PlanStats counts the businesses on a plan by subscription status.
type PlanStats struct {
	Trialing  int `db:"trialing" json:"trialing"`
	Active    int `db:"active" json:"active"`
	PastDue   int `db:"past_due" json:"past_due"`
	Inactive  int `db:"inactive" json:"inactive"`
	Cancelled int `db:"cancelled" json:"cancelled"`
}

// PlanView is one PayLanggan plan in the console.
type PlanView struct {
	platformbilling.PlatformPlan
	Businesses PlanStats `json:"businesses"`
}

// PlanInput is the Super Admin's edit of a plan.
type PlanInput struct {
	Name            string   `json:"name"`
	MonthlyPrice    int64    `json:"monthly_price"`
	TrialDays       int      `json:"trial_days"`
	LandingFeatures []string `json:"landing_features"`
	Active          bool     `json:"active"`
}

var (
	ErrPlanName     = fmt.Errorf("%w: Nama paket wajib diisi (maksimal 100 karakter).", utils.ErrBadRequest)
	ErrPlanPrice    = fmt.Errorf("%w: Harga harus antara Rp10.000 dan Rp100.000.000 dan kelipatan Rp1.000.", utils.ErrBadRequest)
	ErrPlanTrial    = fmt.Errorf("%w: Masa coba harus 0–60 hari.", utils.ErrBadRequest)
	ErrPlanFeatures = fmt.Errorf("%w: Poin landing page maksimal 12, masing-masing 1–120 karakter.", utils.ErrBadRequest)
	ErrPlanDefault  = fmt.Errorf("%w: Paket bawaan untuk pendaftaran baru tidak bisa dinonaktifkan.", utils.ErrConflict)
)

// Plans lists every PayLanggan plan with its businesses per status.
func (s *Service) Plans(ctx context.Context) ([]PlanView, error) {
	plans, err := platformbilling.ListPlans(ctx, s.db, false)
	if err != nil {
		return nil, err
	}
	views := make([]PlanView, 0, len(plans))
	for _, plan := range plans {
		view := PlanView{PlatformPlan: plan}
		if err = s.db.GetContext(ctx, &view.Businesses, `SELECT
 COUNT(*) FILTER (WHERE s.status='trialing') AS trialing,
 COUNT(*) FILTER (WHERE s.status='active') AS active,
 COUNT(*) FILTER (WHERE s.status='past_due') AS past_due,
 COUNT(*) FILTER (WHERE s.status='inactive') AS inactive,
 COUNT(*) FILTER (WHERE s.status='cancelled') AS cancelled
 FROM platform_subscriptions s JOIN businesses b ON b.id=s.business_id
 WHERE s.plan_id=$1 AND NOT b.deleted`, plan.ID); err != nil {
			return nil, err
		}
		views = append(views, view)
	}
	return views, nil
}

func cleanPlanInput(in PlanInput) (PlanInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 100 {
		return in, ErrPlanName
	}
	if in.MonthlyPrice < 10000 || in.MonthlyPrice > 100000000 || in.MonthlyPrice%1000 != 0 {
		return in, ErrPlanPrice
	}
	if in.TrialDays < 0 || in.TrialDays > 60 {
		return in, ErrPlanTrial
	}
	features := make([]string, 0, len(in.LandingFeatures))
	for _, feature := range in.LandingFeatures {
		feature = strings.Join(strings.Fields(feature), " ")
		if feature == "" {
			continue
		}
		if utf8.RuneCountInString(feature) > 120 {
			return in, ErrPlanFeatures
		}
		features = append(features, feature)
	}
	if len(features) > 12 {
		return in, ErrPlanFeatures
	}
	in.LandingFeatures = features
	return in, nil
}

// UpdatePlan saves a plan. Name, trial length, landing page points and
// availability apply at once (a new trial length only to new sign-ups). A new
// price is scheduled PriceChangeNotice ahead, and the admins of every business
// on the plan that is not inactive are emailed; setting the current price
// again cancels a scheduled change.
func (s *Service) UpdatePlan(ctx context.Context, planID string, input PlanInput, actorID string) (*PlanView, error) {
	if !utils.IsID(planID) {
		return nil, utils.ErrNotFound
	}
	in, err := cleanPlanInput(input)
	if err != nil {
		return nil, err
	}
	err = s.withTx(ctx, func(tx *sqlx.Tx) error {
		var current platformbilling.PlatformPlan
		if err := tx.GetContext(ctx, &current, `SELECT id,code,name,monthly_price,trial_days,landing_features,is_default,active,
 sort_order,pending_price,pending_price_effective_at,created_at,updated_at FROM platform_plans WHERE id=$1 FOR UPDATE`, planID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return utils.ErrNotFound
			}
			return err
		}
		if current.IsDefault && !in.Active {
			return ErrPlanDefault
		}
		pending, effective := current.PendingPrice, current.PendingPriceEffectiveAt
		priceScheduled := false
		switch {
		case in.MonthlyPrice == current.MonthlyPrice:
			pending, effective = nil, nil
		case current.PendingPrice == nil || *current.PendingPrice != in.MonthlyPrice:
			at := time.Now().Add(platformbilling.PriceChangeNotice)
			price := in.MonthlyPrice
			pending, effective = &price, &at
			priceScheduled = true
		}
		if _, err := tx.ExecContext(ctx, `UPDATE platform_plans SET name=$2,trial_days=$3,landing_features=$4,active=$5,
 pending_price=$6,pending_price_effective_at=$7,updated_at=NOW() WHERE id=$1`,
			planID, in.Name, in.TrialDays, pq.StringArray(in.LandingFeatures), in.Active, pending, effective); err != nil {
			return err
		}
		old := models.JSONMap{"name": current.Name, "trial_days": current.TrialDays, "active": current.Active,
			"landing_features": []string(current.LandingFeatures), "monthly_price": current.MonthlyPrice}
		next := models.JSONMap{"name": in.Name, "trial_days": in.TrialDays, "active": in.Active,
			"landing_features": in.LandingFeatures, "monthly_price": current.MonthlyPrice}
		if current.PendingPrice != nil {
			old["pending_price"] = *current.PendingPrice
			old["pending_price_effective_at"] = current.PendingPriceEffectiveAt.Format(time.RFC3339)
		}
		if pending != nil {
			next["pending_price"] = *pending
			next["pending_price_effective_at"] = effective.Format(time.RFC3339)
		}
		if err := audit.RecordPlatform(ctx, tx, models.PlatformAuditLog{ActorID: actorID, Action: "update_platform_plan",
			EntityType: "platform_plan", EntityID: planID, OldValue: old, NewValue: next}); err != nil {
			return err
		}
		if !priceScheduled {
			return nil
		}
		notice := platformbilling.PriceChange(in.Name, current.MonthlyPrice, *pending, *effective)
		_, err := tx.ExecContext(ctx, `INSERT INTO platform_email_deliveries(business_id,kind,dedupe_key,recipient,props)
 SELECT s.business_id,'price_change',$2||':'||u.id,lower(u.email),$3 FROM platform_subscriptions s
 JOIN businesses b ON b.id=s.business_id JOIN users u ON u.business_id=s.business_id
 WHERE s.plan_id=$1 AND s.status<>'inactive' AND NOT b.deleted AND u.role='admin' AND u.deactivated_at IS NULL
 ON CONFLICT DO NOTHING`, planID, "price_change:"+planID+":"+effective.UTC().Format(time.RFC3339), notice.JSON())
		return err
	})
	if err != nil {
		return nil, err
	}
	views, err := s.Plans(ctx)
	if err != nil {
		return nil, err
	}
	for i := range views {
		if views[i].ID == planID {
			return &views[i], nil
		}
	}
	return nil, utils.ErrNotFound
}
