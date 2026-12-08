package catalog

import (
	"errors"

	pricinghttp "pay-langgan/internal/handlers/pricing"
	"pay-langgan/internal/middlewares"
	"pay-langgan/internal/models"
	"pay-langgan/internal/services/catalog"
	pricingsvc "pay-langgan/internal/services/pricing"
	"pay-langgan/internal/utils"

	"github.com/labstack/echo/v4"
)

type PlanHandler struct {
	planService *catalog.PlanService
	// Approvals routes sales users' price changes to an admin.
	Approvals *pricingsvc.ApprovalService
}

func NewPlanHandler(planService *catalog.PlanService) *PlanHandler {
	return &PlanHandler{planService: planService}
}

func (h *PlanHandler) List(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	page, limit, search := utils.ParsePagination(c)

	plans, total, err := h.planService.GetAll(businessID, page, limit, search)
	if err != nil {
		return utils.InternalError(c, "Daftar paket belum dapat dimuat. Coba lagi beberapa saat lagi.")
	}

	return utils.SuccessList(c, "Daftar paket dimuat.", plans, &models.Pagination{
		Page: page, Limit: limit, Total: total,
	})
}

func (h *PlanHandler) GetByID(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID plan tidak valid.")
	}

	plan, err := h.planService.GetByID(id, businessID)
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Plan tidak ditemukan.")
		}
		return utils.InternalError(c, "Paket belum dapat dimuat. Coba lagi beberapa saat lagi.")
	}

	return utils.Success(c, "Paket dimuat.", plan)
}

func (h *PlanHandler) Create(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)

	var req models.CreatePlanRequest
	if err := c.Bind(&req); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}

	if h.Approvals != nil && pricinghttp.NeedsApproval(c) {
		plan, approval, err := h.Approvals.CreatePlan(businessID, req, middlewares.GetUserID(c))
		if err != nil {
			return pricinghttp.RespondError(c, err, "Produk tidak ditemukan.", "failed to create plan")
		}
		return pricinghttp.RespondSaved(c, true, "Plan created successfully", plan, approval)
	}

	plan, err := h.planService.Create(businessID, req, middlewares.GetUserID(c))
	if err != nil {
		if errors.Is(err, utils.ErrBadRequest) {
			return utils.BadRequest(c, err.Error())
		}
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Produk tidak ditemukan.")
		}
		return utils.InternalError(c, "Paket belum dapat dibuat. Coba lagi beberapa saat lagi.")
	}

	return utils.SuccessCreated(c, "Paket berhasil dibuat.", plan)
}

func (h *PlanHandler) Update(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID plan tidak valid.")
	}

	var req models.UpdatePlanRequest
	if err := c.Bind(&req); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}

	if h.Approvals != nil && pricinghttp.NeedsApproval(c) {
		plan, approval, err := h.Approvals.UpdatePlan(id, businessID, req, middlewares.GetUserID(c))
		if err != nil {
			return pricinghttp.RespondError(c, err, "Plan tidak ditemukan.", "failed to update plan")
		}
		return pricinghttp.RespondSaved(c, false, "Plan updated successfully", plan, approval)
	}

	plan, err := h.planService.Update(id, businessID, req, middlewares.GetUserID(c))
	if err != nil {
		if errors.Is(err, catalog.ErrRejected) {
			return utils.Conflict(c, err.Error())
		}
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Plan tidak ditemukan.")
		}
		if errors.Is(err, utils.ErrBadRequest) {
			return utils.BadRequest(c, err.Error())
		}
		return utils.InternalError(c, "Paket belum dapat diperbarui. Coba lagi beberapa saat lagi.")
	}

	return utils.Success(c, "Paket berhasil diperbarui.", plan)
}

func (h *PlanHandler) Delete(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID plan tidak valid.")
	}

	err = h.planService.Delete(id, businessID, middlewares.GetUserID(c))
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Plan tidak ditemukan.")
		}
		if errors.Is(err, utils.ErrConflict) {
			return catalogError(c, err, "", "")
		}
		return utils.InternalError(c, "Paket belum dapat dihapus. Coba lagi beberapa saat lagi.")
	}

	return utils.Success(c, "Paket berhasil dihapus.", nil)
}
