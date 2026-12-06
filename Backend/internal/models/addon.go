package models

import (
	"time"
)

// Attachment kinds of an add-on on a product.
const (
	AttachmentMandatory   = "mandatory"
	AttachmentRecommended = "recommended"
	AttachmentOptional    = "optional"
)

// IsAttachment reports whether kind is a known attachment kind.
func IsAttachment(kind string) bool {
	return kind == AttachmentMandatory || kind == AttachmentRecommended || kind == AttachmentOptional
}

// AddOn belongs to a service and is offered on the products it is attached to.
type AddOn struct {
	VisibleInCheckout bool       `db:"visible_in_checkout" json:"visible_in_checkout"`
	ID                string     `db:"id" json:"id"`
	ServiceID         string     `db:"service_id" json:"service_id"`
	Name              string     `db:"name" json:"name"`
	Price             float64    `db:"price" json:"price"`
	BillingCycle      string     `db:"billing_cycle" json:"billing_cycle"`
	Meta              JSONMap    `db:"meta" json:"meta"`
	ArchivedAt        *time.Time `db:"archived_at" json:"archived_at"`
	SubscriptionCount int        `db:"subscription_count" json:"subscription_count"`
	// ApprovalStatus is pending for an item created by sales until an admin
	// approves it; only approved items can be sold.
	ApprovalStatus string `db:"approval_status" json:"approval_status"`
	// PendingPricing reports an open request to change the price.
	PendingPricing bool              `db:"pending_pricing" json:"pending_pricing"`
	Attachments    []AddOnAttachment `db:"-" json:"attachments"`
	CreatedAt      time.Time         `db:"created_at" json:"created_at"`
}

// AddOnAttachment says that an add-on is offered on a product, and how.
type AddOnAttachment struct {
	ProductID  string `db:"product_id" json:"product_id"`
	AddOnID    string `db:"add_on_id" json:"-"`
	Attachment string `db:"attachment" json:"attachment"`
}

// ProductAddOn is an add-on as offered on one product.
type ProductAddOn struct {
	ID                string  `db:"id"`
	Name              string  `db:"name"`
	Price             float64 `db:"price"`
	BillingCycle      string  `db:"billing_cycle"`
	VisibleInCheckout bool    `db:"visible_in_checkout"`
	Attachment        string  `db:"attachment"`
}
