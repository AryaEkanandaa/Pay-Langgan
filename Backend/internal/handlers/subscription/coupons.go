package subscription

import (
	"errors"

	"pay-langgan/internal/middlewares"
	"pay-langgan/internal/models"
	"pay-langgan/internal/utils"

	"github.com/labstack/echo/v4"
)

func (h *SubscriptionHandler) ApplyCoupon(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	userID := middlewares.GetUserID(c)
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID langganan tidak valid.")
	}

	var req models.ApplyCouponRequest
	if err := c.Bind(&req); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}

	detail, err := h.subscriptionService.ApplyCoupon(id, businessID, userID, req.CouponCode)
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Langganan atau kupon tidak ditemukan.")
		}
		if errors.Is(err, utils.ErrConflict) {
			return utils.Conflict(c, "Kupon ini sudah dipasang di langganan ini.")
		}
		return utils.BadRequest(c, err.Error())
	}

	return utils.Success(c, "Coupon applied to subscription successfully", detail)
}

func (h *SubscriptionHandler) RemoveCoupon(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	userID := middlewares.GetUserID(c)
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID langganan tidak valid.")
	}
	couponID, err := utils.ParseID(c.Param("coupon_id"))
	if err != nil {
		return utils.BadRequest(c, "ID kupon tidak valid.")
	}

	detail, err := h.subscriptionService.RemoveCoupon(id, businessID, userID, couponID)
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Langganan atau kupon tidak ditemukan.")
		}
		return utils.InternalError(c, "failed to remove coupon")
	}

	return utils.Success(c, "Coupon removed from subscription successfully", detail)
}
