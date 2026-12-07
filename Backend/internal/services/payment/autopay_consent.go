package payment

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"pay-langgan/internal/models"
	"pay-langgan/internal/repositories/audit"
	"pay-langgan/internal/utils"
)

type AutopaySettings struct {
	SubscriptionID   string    `db:"subscription_id" json:"subscription_id"`
	PaymentMethodID  string    `db:"payment_method_id" json:"payment_method_id"`
	Enabled          bool      `db:"enabled" json:"enabled"`
	ConsentReference string    `db:"consent_reference" json:"consent_reference"`
	ConsentedAt      time.Time `db:"consented_at" json:"consented_at"`
	ConsentExpiresAt time.Time `db:"consent_expires_at" json:"consent_expires_at"`
	MaxAmount        int64     `db:"max_amount" json:"max_amount"`
	EffectiveAt      time.Time `db:"effective_at" json:"effective_at"`
	UpdatedAt        time.Time `db:"updated_at" json:"updated_at"`
	UpdatedBy        *string   `db:"updated_by" json:"updated_by,omitempty"`
}

type AutopayRequest struct {
	Enabled          bool      `json:"enabled"`
	PaymentMethodID  string    `json:"payment_method_id"`
	ConsentReference string    `json:"consent_reference"`
	ConsentedAt      time.Time `json:"consented_at"`
	ConsentExpiresAt time.Time `json:"consent_expires_at"`
	MaxAmount        int64     `json:"max_amount"`
}

func (s *CheckoutService) AutopaySettings(ctx context.Context, id string, businessID string) (*AutopaySettings, error) {
	var exists bool
	if err := s.db.GetContext(ctx, &exists, `SELECT EXISTS(SELECT 1 FROM subscriptions s JOIN customers c ON c.id=s.customer_id WHERE s.id=$1 AND c.business_id=$2)`, id, businessID); err != nil {
		return nil, err
	}
	if !exists {
		return nil, utils.ErrNotFound
	}
	var settings AutopaySettings
	err := s.db.GetContext(ctx, &settings, `SELECT * FROM subscription_autopay WHERE subscription_id=$1`, id)
	if err == sql.ErrNoRows {
		return &AutopaySettings{SubscriptionID: id}, nil
	}
	return &settings, err
}

func (s *CheckoutService) SetAutopay(ctx context.Context, id string, businessID string, userID string, r AutopayRequest) (*AutopaySettings, error) {
	if !utils.IsID(id) || !utils.IsID(userID) || businessID == "" {
		return nil, utils.ErrBadRequest
	}
	r.ConsentReference = strings.TrimSpace(r.ConsentReference)
	if r.Enabled && (!utils.IsID(r.PaymentMethodID) || r.ConsentReference == "" || len(r.ConsentReference) > 255 ||
		r.ConsentedAt.IsZero() || r.ConsentedAt.After(time.Now()) || !r.ConsentExpiresAt.After(time.Now()) ||
		r.MaxAmount < 5000 || r.MaxAmount > 200000000) {
		return nil, fmt.Errorf("%w: metode pembayaran, bukti persetujuan pelanggan, tanggal yang valid, dan batas nominal wajib diisi", utils.ErrBadRequest)
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var sub struct {
		CustomerID string  `db:"customer_id"`
		Status     string  `db:"status"`
		Cycle      *string `db:"billing_cycle"`
	}
	err = tx.GetContext(ctx, &sub, `SELECT s.customer_id,s.status,s.billing_cycle FROM subscriptions s JOIN customers c ON c.id=s.customer_id
 WHERE s.id=$1 AND c.business_id=$2 FOR UPDATE OF s`, id, businessID)
	if err == sql.ErrNoRows {
		return nil, utils.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if r.Enabled {
		if sub.Status != "active" || sub.Cycle == nil || (*sub.Cycle != "monthly" && *sub.Cycle != "yearly") {
			return nil, fmt.Errorf("%w: autopay hanya bisa untuk langganan aktif yang punya jadwal tagihan", utils.ErrConflict)
		}
		var valid bool
		if err := tx.GetContext(ctx, &valid, `SELECT EXISTS(SELECT 1 FROM payment_methods pm
 JOIN customers c ON c.id=pm.customer_id JOIN business_payment_gateways bg ON bg.business_id=c.business_id AND bg.provider=pm.provider
 WHERE pm.id=$1 AND pm.customer_id=$2 AND pm.provider IN ('xendit','midtrans'))`, r.PaymentMethodID, sub.CustomerID); err != nil {
			return nil, err
		}
		if !valid {
			return nil, fmt.Errorf("%w: metode pembayaran ini bukan milik pelanggan tersebut", utils.ErrBadRequest)
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO subscription_autopay(subscription_id,payment_method_id,enabled,consent_reference,consented_at,consent_expires_at,max_amount,updated_by)
 VALUES($1,$2,TRUE,$3,$4,$5,$6,$7) ON CONFLICT(subscription_id) DO UPDATE SET payment_method_id=$2,enabled=TRUE,
 consent_reference=$3,consented_at=$4,consent_expires_at=$5,max_amount=$6,updated_by=$7,
 effective_at=(NOW() AT TIME ZONE 'UTC'),updated_at=(NOW() AT TIME ZONE 'UTC')`, id, r.PaymentMethodID, r.ConsentReference, r.ConsentedAt.UTC(), r.ConsentExpiresAt.UTC(), r.MaxAmount, userID)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE subscription_autopay SET enabled=FALSE,updated_by=$2,updated_at=(NOW() AT TIME ZONE 'UTC') WHERE subscription_id=$1`, id, userID)
	}
	if err != nil {
		return nil, err
	}
	// Preserve each consent grant/revocation independently of the current setting.
	entry := audit.Entry(businessID, userID, "set_autopay", "subscription", fmt.Sprint(id), nil, auditValue(r))
	if err = audit.Record(ctx, tx, entry); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return s.AutopaySettings(ctx, id, businessID)
}

// auditValue converts a value to the JSON object stored in an audit entry,
// exactly as it would be serialized to JSON.
func auditValue(value any) models.JSONMap {
	result := models.JSONMap{}
	if raw, err := json.Marshal(value); err == nil {
		_ = json.Unmarshal(raw, &result)
	}
	return result
}
