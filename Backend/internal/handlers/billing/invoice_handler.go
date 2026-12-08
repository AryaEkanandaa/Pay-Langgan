package billing

import (
	"errors"
	"log"
	"strings"

	"pay-langgan/internal/middlewares"
	"pay-langgan/internal/models"
	billingservice "pay-langgan/internal/services/billing"
	"pay-langgan/internal/utils"

	"github.com/labstack/echo/v4"
)

type InvoiceHandler struct {
	service *billingservice.InvoiceService
}

func NewInvoiceHandler(service *billingservice.InvoiceService) *InvoiceHandler {
	return &InvoiceHandler{service: service}
}

func (h *InvoiceHandler) List(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	page, limit, search := utils.ParsePagination(c)
	status := c.QueryParam("status")
	if status != "" && status != "pending" && status != "paid" && status != "failed" && status != "cancelled" {
		return utils.BadRequest(c, "Filter status invoice tidak valid.")
	}

	invoices, total, err := h.service.List(businessID, page, limit, status, search)
	if err != nil {
		return utils.InternalError(c, "Daftar invoice belum dapat dimuat. Coba lagi beberapa saat lagi.")
	}
	return utils.SuccessList(c, "Daftar invoice dimuat.", invoices, &models.Pagination{
		Page: page, Limit: limit, Total: total,
	})
}

func (h *InvoiceHandler) GetByID(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID invoice tidak valid.")
	}

	invoice, err := h.service.GetDetail(id, businessID)
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Invoice tidak ditemukan.")
		}
		return utils.InternalError(c, "Invoice belum dapat dimuat. Coba lagi beberapa saat lagi.")
	}
	return utils.Success(c, "Invoice dimuat.", invoice)
}

func (h *InvoiceHandler) MarkPaid(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID invoice tidak valid.")
	}

	invoice, err := h.service.MarkPaid(id, businessID, middlewares.GetUserID(c))
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Invoice tidak ditemukan.")
		}
		if errors.Is(err, utils.ErrConflict) {
			return utils.Conflict(c, strings.TrimPrefix(err.Error(), utils.ErrConflict.Error()+": "))
		}
		log.Printf("ERROR mark invoice paid: %v", err)
		return utils.InternalError(c, "Invoice belum dapat ditandai lunas. Coba lagi beberapa saat lagi.")
	}
	return utils.Success(c, "Invoice ditandai lunas.", invoice)
}
