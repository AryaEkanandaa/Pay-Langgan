package catalog

import (
	"errors"
	"strings"

	"pay-langgan/internal/middlewares"
	"pay-langgan/internal/models"
	"pay-langgan/internal/utils"

	"github.com/labstack/echo/v4"
)

// catalogError answers with the status that matches a catalog service error.
func catalogError(c echo.Context, err error, notFound, failed string) error {
	switch {
	case errors.Is(err, utils.ErrNotFound):
		return utils.NotFound(c, notFound)
	case errors.Is(err, utils.ErrBadRequest):
		return utils.BadRequest(c, err.Error())
	case errors.Is(err, utils.ErrConflict):
		return utils.Conflict(c, strings.TrimPrefix(err.Error(), utils.ErrConflict.Error()+": ")+". Arsipkan saja agar tidak bisa dipilih lagi.")
	}
	return utils.InternalError(c, failed)
}

func (h *ProductHandler) Archive(c echo.Context) error { return h.setArchived(c, true) }
func (h *ProductHandler) Restore(c echo.Context) error { return h.setArchived(c, false) }

func (h *ProductHandler) setArchived(c echo.Context, archived bool) error {
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID produk tidak valid.")
	}
	product, err := h.productService.SetArchived(id, middlewares.GetBusinessID(c), archived, middlewares.GetUserID(c))
	if err != nil {
		return catalogError(c, err, "Produk tidak ditemukan.", "failed to archive product")
	}
	return utils.Success(c, "Product updated successfully", product)
}

func (h *PlanHandler) Archive(c echo.Context) error { return h.setArchived(c, true) }
func (h *PlanHandler) Restore(c echo.Context) error { return h.setArchived(c, false) }

func (h *PlanHandler) setArchived(c echo.Context, archived bool) error {
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID plan tidak valid.")
	}
	plan, err := h.planService.SetArchived(id, middlewares.GetBusinessID(c), archived, middlewares.GetUserID(c))
	if err != nil {
		return catalogError(c, err, "Plan tidak ditemukan.", "failed to archive plan")
	}
	return utils.Success(c, "Plan updated successfully", plan)
}

func (h *AddOnHandler) Archive(c echo.Context) error { return h.setArchived(c, true) }
func (h *AddOnHandler) Restore(c echo.Context) error { return h.setArchived(c, false) }

func (h *AddOnHandler) setArchived(c echo.Context, archived bool) error {
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID add-on tidak valid.")
	}
	addOn, err := h.addOnService.SetArchived(id, middlewares.GetBusinessID(c), archived, middlewares.GetUserID(c))
	if err != nil {
		return catalogError(c, err, "Add-on tidak ditemukan.", "failed to archive add-on")
	}
	return utils.Success(c, "Add-on updated successfully", addOn)
}

// Attach handles PUT /products/:id/add-ons/:add_on_id: attach an add-on, or change how.
func (h *AddOnHandler) Attach(c echo.Context) error {
	productID, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID produk tidak valid.")
	}
	addOnID, err := utils.ParseID(c.Param("add_on_id"))
	if err != nil {
		return utils.BadRequest(c, "ID add-on tidak valid.")
	}
	var req models.AttachAddOnRequest
	if err := c.Bind(&req); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}
	addOn, err := h.addOnService.Attach(productID, addOnID, middlewares.GetBusinessID(c), req.Attachment, middlewares.GetUserID(c))
	if err != nil {
		return catalogError(c, err, "product or add-on not found", "failed to attach add-on")
	}
	return utils.Success(c, "Add-on attached successfully", addOn)
}

// Detach handles DELETE /products/:id/add-ons/:add_on_id.
func (h *AddOnHandler) Detach(c echo.Context) error {
	productID, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID produk tidak valid.")
	}
	addOnID, err := utils.ParseID(c.Param("add_on_id"))
	if err != nil {
		return utils.BadRequest(c, "ID add-on tidak valid.")
	}
	addOn, err := h.addOnService.Detach(productID, addOnID, middlewares.GetBusinessID(c), middlewares.GetUserID(c))
	if err != nil {
		return catalogError(c, err, "add-on is not attached to this product", "failed to detach add-on")
	}
	return utils.Success(c, "Add-on detached successfully", addOn)
}
