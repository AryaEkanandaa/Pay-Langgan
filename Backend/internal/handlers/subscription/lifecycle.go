package subscription

import (
	"errors"

	"pay-langgan/internal/middlewares"
	"pay-langgan/internal/models"
	"pay-langgan/internal/services/subscription"
	"pay-langgan/internal/utils"

	"github.com/labstack/echo/v4"
)

func (h *SubscriptionHandler) Cancel(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	userID := middlewares.GetUserID(c)
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID langganan tidak valid.")
	}

	var req models.CancelSubscriptionRequest
	if err := c.Bind(&req); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}

	// Sales only ask for a cancellation; an admin approves it.
	if middlewares.GetRole(c) == string(models.RoleSales) {
		detail, err := h.subscriptionService.RequestCancel(id, businessID, req.Reason, userID)
		switch {
		case errors.Is(err, utils.ErrNotFound):
			return utils.NotFound(c, "Langganan tidak ditemukan.")
		case errors.Is(err, subscription.ErrCancelPending):
			return utils.Conflict(c, err.Error())
		case err != nil:
			return utils.BadRequest(c, err.Error())
		}
		return utils.SuccessCreated(c, "Pembatalan menunggu persetujuan admin.", detail)
	}

	detail, err := h.subscriptionService.Cancel(id, businessID, userID, req.Reason)
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Langganan tidak ditemukan.")
		}
		if errors.Is(err, utils.ErrConflict) {
			return utils.Conflict(c, err.Error())
		}
		return utils.BadRequest(c, err.Error())
	}

	return utils.Success(c, "Subscription cancelled successfully", detail)
}

func (h *SubscriptionHandler) Pause(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	userID := middlewares.GetUserID(c)
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID langganan tidak valid.")
	}

	var req models.PauseSubscriptionRequest
	if err := c.Bind(&req); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}

	detail, err := h.subscriptionService.Pause(id, businessID, userID, req.Reason)
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Langganan tidak ditemukan.")
		}
		return utils.BadRequest(c, err.Error())
	}

	return utils.Success(c, "Subscription paused successfully", detail)
}

func (h *SubscriptionHandler) Resume(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	userID := middlewares.GetUserID(c)
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID langganan tidak valid.")
	}

	detail, err := h.subscriptionService.Resume(id, businessID, userID)
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Langganan tidak ditemukan.")
		}
		return utils.BadRequest(c, err.Error())
	}

	return utils.Success(c, "Subscription resumed successfully", detail)
}
