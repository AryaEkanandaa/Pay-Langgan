// Package pricing serves the pricing approval endpoints and the responses of
// catalog and coupon changes that wait for an admin.
package pricing

import (
	"errors"
	"log"

	"pay-langgan/internal/middlewares"
	"pay-langgan/internal/models"
	catalogsvc "pay-langgan/internal/services/catalog"
	couponsvc "pay-langgan/internal/services/coupon"
	pricingsvc "pay-langgan/internal/services/pricing"
	"pay-langgan/internal/utils"

	"github.com/labstack/echo/v4"
)

type Handler struct {
	Service *pricingsvc.ApprovalService
}

// NeedsApproval reports whether the signed-in user's money changes wait for
// an admin: sales users do, admins change prices directly.
func NeedsApproval(c echo.Context) bool {
	return middlewares.GetRole(c) == string(models.RoleSales)
}

// RespondError answers a failed change. Messages written for the dashboard
// user are passed through.
func RespondError(c echo.Context, err error, notFound, failed string) error {
	switch {
	case errors.Is(err, catalogsvc.ErrRejected), errors.Is(err, couponsvc.ErrRejected):
		return utils.Conflict(c, err.Error())
	case errors.Is(err, utils.ErrNotFound):
		return utils.NotFound(c, notFound)
	case errors.Is(err, utils.ErrConflict):
		return utils.Conflict(c, pricingsvc.Message(err, err.Error()))
	case errors.Is(err, utils.ErrBadRequest):
		return utils.BadRequest(c, pricingsvc.Message(err, err.Error()))
	}
	log.Printf("ERROR %s: %v", failed, err)
	return utils.InternalError(c, failed)
}

// RespondSaved answers a change made by sales; when part of it waits for an
// admin, the message says so.
func RespondSaved(c echo.Context, created bool, message string, data interface{}, approval *models.PricingApproval) error {
	if approval != nil {
		message = "Perubahan harga menunggu persetujuan admin."
		if approval.Change.Kind == models.PricingChangeCreate {
			message = "Tersimpan; menunggu persetujuan admin sebelum bisa dipakai."
		}
	}
	if created {
		return utils.SuccessCreated(c, message, data)
	}
	return utils.Success(c, message, data)
}

func (h *Handler) List(c echo.Context) error {
	page, limit, _ := utils.ParsePagination(c)
	list, total, err := h.Service.List(middlewares.GetBusinessID(c), c.QueryParam("status"), page, limit)
	if err != nil {
		return RespondError(c, err, "pricing approvals not found", "failed to retrieve pricing approvals")
	}
	return utils.SuccessList(c, "Pricing approvals retrieved successfully", list, &models.Pagination{Page: page, Limit: limit, Total: total})
}

func (h *Handler) Create(c echo.Context) error {
	var req models.CreatePricingApprovalRequest
	if err := c.Bind(&req); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}
	approval, err := h.Service.Request(middlewares.GetBusinessID(c), req, middlewares.GetUserID(c))
	if err != nil {
		return RespondError(c, err, "item not found", "failed to request pricing change")
	}
	return utils.SuccessCreated(c, "Perubahan harga menunggu persetujuan admin.", approval)
}

func (h *Handler) Approve(c echo.Context) error {
	return h.decide(c, true)
}

func (h *Handler) Reject(c echo.Context) error {
	return h.decide(c, false)
}

func (h *Handler) decide(c echo.Context, approve bool) error {
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID persetujuan harga tidak valid.")
	}
	businessID, actorID := middlewares.GetBusinessID(c), middlewares.GetUserID(c)
	var approval *models.PricingApproval
	message := "Perubahan harga disetujui."
	if approve {
		approval, err = h.Service.Approve(c.Request().Context(), id, businessID, actorID)
	} else {
		message = "Perubahan harga ditolak."
		approval, err = h.Service.Reject(c.Request().Context(), id, businessID, actorID)
	}
	if err != nil {
		return RespondError(c, err, "pricing approval not found", "failed to decide pricing approval")
	}
	if approval.EntityType == models.PricingEntitySubscription {
		message = "Pembatalan langganan ditolak; langganan tetap berjalan."
		if approve {
			message = "Pembatalan langganan disetujui."
		}
	}
	return utils.Success(c, message, approval)
}
