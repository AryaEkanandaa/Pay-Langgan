package models

type CreateServiceRequest struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Meta        JSONMap `json:"meta"`
}

type UpdateServiceRequest struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Meta        JSONMap `json:"meta"`
}

type CreateProductRequest struct {
	ServiceID   string  `json:"service_id"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Status      string  `json:"status"`
	Meta        JSONMap `json:"meta"`
}

type UpdateProductRequest struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Status      string  `json:"status"`
	Meta        JSONMap `json:"meta"`
}

type CreatePlanRequest struct {
	ProductID    string  `json:"product_id"`
	Name         string  `json:"name"`
	Price        float64 `json:"price"`
	BillingCycle string  `json:"billing_cycle"`
	TrialDays    int     `json:"trial_days"`
	Meta         JSONMap `json:"meta"`
}

type UpdatePlanRequest struct {
	Name         string  `json:"name"`
	Price        float64 `json:"price"`
	BillingCycle string  `json:"billing_cycle"`
	TrialDays    *int    `json:"trial_days"`
	Meta         JSONMap `json:"meta"`
}

type CreateAddOnRequest struct {
	VisibleInCheckout *bool  `json:"visible_in_checkout"`
	ServiceID         string `json:"service_id"`
	// ProductID, when set, attaches the new add-on to that product right away,
	// as Attachment (default optional).
	ProductID    string  `json:"product_id"`
	Attachment   string  `json:"attachment"`
	Name         string  `json:"name"`
	Price        float64 `json:"price"`
	BillingCycle string  `json:"billing_cycle"`
	Meta         JSONMap `json:"meta"`
}

type UpdateAddOnRequest struct {
	VisibleInCheckout *bool   `json:"visible_in_checkout"`
	Name              string  `json:"name"`
	Price             float64 `json:"price"`
	BillingCycle      string  `json:"billing_cycle"`
	Meta              JSONMap `json:"meta"`
}

type AttachAddOnRequest struct {
	Attachment string `json:"attachment"`
}
