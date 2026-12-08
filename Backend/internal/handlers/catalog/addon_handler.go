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

type AddOnHandler struct {
	addOnService *catalog.AddOnService
	// Approvals routes sales users' price changes to an admin.
	Approvals *pricingsvc.ApprovalService
}

func NewAddOnHandler(addOnService *catalog.AddOnService) *AddOnHandler {
	return &AddOnHandler{addOnService: addOnService}
}

func (h *AddOnHandler) List(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	page, limit, search := utils.ParsePagination(c)

	addOns, total, err := h.addOnService.GetAll(businessID, page, limit, search)
	if err != nil {
		return utils.InternalError(c, "Daftar add-on belum dapat dimuat. Coba lagi beberapa saat lagi.")
	}

	return utils.SuccessList(c, "Daftar add-on dimuat.", addOns, &models.Pagination{
		Page: page, Limit: limit, Total: total,
	})
}

func (h *AddOnHandler) GetByID(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID add-on tidak valid.")
	}

	addOn, err := h.addOnService.GetByID(id, businessID)
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Add-on tidak ditemukan.")
		}
		return utils.InternalError(c, "Add-on belum dapat dimuat. Coba lagi beberapa saat lagi.")
	}

	return utils.Success(c, "Add-on dimuat.", addOn)
}

func (h *AddOnHandler) Create(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)

	var req models.CreateAddOnRequest
	if err := c.Bind(&req); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}

	if h.Approvals != nil && pricinghttp.NeedsApproval(c) {
		addOn, approval, err := h.Approvals.CreateAddOn(businessID, req, middlewares.GetUserID(c))
		if err != nil {
			return pricinghttp.RespondError(c, err, "Produk tidak ditemukan.", "failed to create add-on")
		}
		return pricinghttp.RespondSaved(c, true, "Add-on created successfully", addOn, approval)
	}

	addOn, err := h.addOnService.Create(businessID, req, middlewares.GetUserID(c))
	if err != nil {
		if errors.Is(err, utils.ErrBadRequest) {
			return utils.BadRequest(c, err.Error())
		}
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Produk tidak ditemukan.")
		}
		return utils.InternalError(c, "Add-on belum dapat dibuat. Coba lagi beberapa saat lagi.")
	}

	return utils.SuccessCreated(c, "Add-on berhasil dibuat.", addOn)
}

func (h *AddOnHandler) Update(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID add-on tidak valid.")
	}

	var req models.UpdateAddOnRequest
	if err := c.Bind(&req); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}

	if h.Approvals != nil && pricinghttp.NeedsApproval(c) {
		addOn, approval, err := h.Approvals.UpdateAddOn(id, businessID, req, middlewares.GetUserID(c))
		if err != nil {
			return pricinghttp.RespondError(c, err, "Add-on tidak ditemukan.", "failed to update add-on")
		}
		return pricinghttp.RespondSaved(c, false, "Add-on updated successfully", addOn, approval)
	}

	addOn, err := h.addOnService.Update(id, businessID, req, middlewares.GetUserID(c))
	if err != nil {
		if errors.Is(err, catalog.ErrRejected) {
			return utils.Conflict(c, err.Error())
		}
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Add-on tidak ditemukan.")
		}
		if errors.Is(err, utils.ErrBadRequest) {
			return utils.BadRequest(c, err.Error())
		}
		return utils.InternalError(c, "Add-on belum dapat diperbarui. Coba lagi beberapa saat lagi.")
	}

	return utils.Success(c, "Add-on berhasil diperbarui.", addOn)
}

func (h *AddOnHandler) Delete(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID add-on tidak valid.")
	}

	err = h.addOnService.Delete(id, businessID, middlewares.GetUserID(c))
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Add-on tidak ditemukan.")
		}
		if errors.Is(err, utils.ErrConflict) {
			return catalogError(c, err, "", "")
		}
		return utils.InternalError(c, "Add-on belum dapat dihapus. Coba lagi beberapa saat lagi.")
	}

	return utils.Success(c, "Add-on berhasil dihapus.", nil)
}
