package subscription

import (
	"errors"
	"log"

	"pay-langgan/internal/middlewares"
	"pay-langgan/internal/models"
	customerrepo "pay-langgan/internal/repositories/customer"
	"pay-langgan/internal/services/subscription"
	"pay-langgan/internal/utils"

	"github.com/labstack/echo/v4"
)

type SubscriptionHandler struct {
	subscriptionService        *subscription.SubscriptionService
	subscriptionPricingService *subscription.SubscriptionPricingService
}

func NewSubscriptionHandler(subscriptionService *subscription.SubscriptionService, pricingService *subscription.SubscriptionPricingService) *SubscriptionHandler {
	return &SubscriptionHandler{
		subscriptionService:        subscriptionService,
		subscriptionPricingService: pricingService,
	}
}

func (h *SubscriptionHandler) List(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	page, limit, _ := utils.ParsePagination(c)
	status := c.QueryParam("status")
	search := c.QueryParam("search")

	if status != "" && status != "pending" && status != "trial" && status != "active" && status != "paused" && status != "cancelled" {
		return utils.BadRequest(c, "Filter status tidak valid.")
	}

	subscriptions, total, err := h.subscriptionService.List(businessID, page, limit, status, search)
	if err != nil {
		return utils.InternalError(c, "Daftar langganan belum dapat dimuat. Coba lagi beberapa saat lagi.")
	}

	return utils.SuccessList(c, "Daftar langganan dimuat.", subscriptions, &models.Pagination{
		Page: page, Limit: limit, Total: total,
	})
}

func (h *SubscriptionHandler) GetByID(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID langganan tidak valid.")
	}

	detail, err := h.subscriptionService.GetDetail(id, businessID)
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Langganan tidak ditemukan.")
		}
		return utils.InternalError(c, "Langganan belum dapat dimuat. Coba lagi beberapa saat lagi.")
	}

	return utils.Success(c, "Langganan dimuat.", detail)
}

func (h *SubscriptionHandler) Create(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	userID := middlewares.GetUserID(c)

	var req models.CreateSubscriptionRequest
	if err := c.Bind(&req); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}

	detail, err := h.subscriptionService.Create(businessID, userID, req)
	if err != nil {
		if errors.Is(err, models.ErrCouponUnusable) {
			return utils.BadRequest(c, err.Error())
		}
		if errors.Is(err, customerrepo.ErrArchived) {
			return utils.Conflict(c, "Pelanggan ini diarsipkan. Pulihkan pelanggan dulu sebelum membuat langganan baru.")
		}
		if errors.Is(err, utils.ErrBadRequest) {
			return utils.BadRequest(c, "Pelanggan dan plan wajib dipilih.")
		}
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Pelanggan atau plan tidak ditemukan.")
		}
		log.Printf("ERROR create subscription: %v", err)
		return utils.InternalError(c, "Langganan belum dapat dibuat. Coba lagi beberapa saat lagi.")
	}

	return utils.SuccessCreated(c, "Langganan berhasil dibuat.", detail)
}

func (h *SubscriptionHandler) Preview(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)

	var req models.SubscriptionPreviewRequest
	if err := c.Bind(&req); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}

	result, err := h.subscriptionPricingService.CalculatePreview(businessID, req)
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Plan tidak ditemukan.")
		}
		return utils.BadRequest(c, err.Error())
	}

	return utils.Success(c, "Pratinjau langganan dihitung.", result)
}
