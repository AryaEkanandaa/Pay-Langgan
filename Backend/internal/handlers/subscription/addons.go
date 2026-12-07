package subscription

import (
	"errors"

	"pay-langgan/internal/middlewares"
	"pay-langgan/internal/models"
	"pay-langgan/internal/utils"

	"github.com/labstack/echo/v4"
)

func (h *SubscriptionHandler) AddAddOn(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	userID := middlewares.GetUserID(c)
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID langganan tidak valid.")
	}

	var req models.AddSubAddOnRequest
	if err := c.Bind(&req); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}

	detail, err := h.subscriptionService.AddAddOn(id, businessID, userID, req.AddOnID, req.Quantity)
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Langganan atau add-on tidak ditemukan.")
		}
		if errors.Is(err, utils.ErrBadRequest) {
			return utils.BadRequest(c, "Jumlah minimal 1.")
		}
		return utils.InternalError(c, "failed to add add-on")
	}

	return utils.Success(c, "Add-on added to subscription successfully", detail)
}

func (h *SubscriptionHandler) RemoveAddOn(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	userID := middlewares.GetUserID(c)
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID langganan tidak valid.")
	}
	addOnID, err := utils.ParseID(c.Param("add_on_id"))
	if err != nil {
		return utils.BadRequest(c, "ID add-on tidak valid.")
	}

	detail, err := h.subscriptionService.RemoveAddOn(id, businessID, userID, addOnID)
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Langganan tidak ditemukan.")
		}
		return utils.InternalError(c, "failed to remove add-on")
	}

	return utils.Success(c, "Add-on removed from subscription successfully", detail)
}
