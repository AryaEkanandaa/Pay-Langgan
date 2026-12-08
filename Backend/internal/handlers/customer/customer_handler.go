package customer

import (
	"errors"

	"pay-langgan/internal/middlewares"
	"pay-langgan/internal/models"
	customerrepo "pay-langgan/internal/repositories/customer"
	"pay-langgan/internal/services/customer"
	"pay-langgan/internal/utils"

	"github.com/labstack/echo/v4"
)

type CustomerHandler struct {
	customerService *customer.CustomerService
}

func NewCustomerHandler(customerService *customer.CustomerService) *CustomerHandler {
	return &CustomerHandler{customerService: customerService}
}

func (h *CustomerHandler) List(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	page, limit, search := utils.ParsePagination(c)

	customers, total, err := h.customerService.GetAll(businessID, page, limit, customerrepo.ListFilter{
		Search: search, Status: c.QueryParam("status"), Archived: c.QueryParam("archived"),
	})
	if err != nil {
		if errors.Is(err, utils.ErrBadRequest) {
			return utils.BadRequest(c, "Filter pelanggan tidak valid.")
		}
		return utils.InternalError(c, "Daftar pelanggan belum dapat dimuat. Coba lagi beberapa saat lagi.")
	}

	return utils.SuccessList(c, "Daftar pelanggan dimuat.", customers, &models.Pagination{
		Page: page, Limit: limit, Total: total,
	})
}

func (h *CustomerHandler) GetByID(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID pelanggan tidak valid.")
	}

	cust, err := h.customerService.GetByID(id, businessID)
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Pelanggan tidak ditemukan.")
		}
		return utils.InternalError(c, "Pelanggan belum dapat dimuat. Coba lagi beberapa saat lagi.")
	}

	return utils.Success(c, "Pelanggan dimuat.", cust)
}

func (h *CustomerHandler) Create(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)

	var req models.CreateCustomerRequest
	if err := c.Bind(&req); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}

	cust, err := h.customerService.Create(businessID, req, middlewares.GetUserID(c))
	if err != nil {
		if errors.Is(err, utils.ErrConflict) {
			return utils.Conflict(c, "Pelanggan dengan email ini sudah terdaftar. Gunakan data pelanggan yang ada.")
		}
		if errors.Is(err, utils.ErrBadRequest) {
			return utils.BadRequest(c, err.Error())
		}
		return utils.InternalError(c, "Pelanggan belum dapat dibuat. Coba lagi beberapa saat lagi.")
	}

	return utils.SuccessCreated(c, "Pelanggan berhasil dibuat.", cust)
}

func (h *CustomerHandler) Update(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID pelanggan tidak valid.")
	}

	var req models.UpdateCustomerRequest
	if err := c.Bind(&req); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}

	cust, err := h.customerService.Update(id, businessID, req, middlewares.GetUserID(c))
	if err != nil {
		if errors.Is(err, utils.ErrConflict) {
			return utils.Conflict(c, "Pelanggan dengan email ini sudah terdaftar. Gunakan data pelanggan yang ada.")
		}
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Pelanggan tidak ditemukan.")
		}
		if errors.Is(err, utils.ErrBadRequest) {
			return utils.BadRequest(c, err.Error())
		}
		return utils.InternalError(c, "Pelanggan belum dapat diperbarui. Coba lagi beberapa saat lagi.")
	}

	return utils.Success(c, "Pelanggan berhasil diperbarui.", cust)
}

func (h *CustomerHandler) Delete(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID pelanggan tidak valid.")
	}

	err = h.customerService.Delete(id, businessID, middlewares.GetUserID(c))
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Pelanggan tidak ditemukan.")
		}
		if errors.Is(err, customerrepo.ErrHasHistory) {
			return utils.Conflict(c, "Pelanggan ini punya riwayat langganan, invoice, atau pembayaran, jadi tidak bisa dihapus. Arsipkan pelanggan ini agar riwayatnya tetap tersimpan.")
		}
		return utils.InternalError(c, "Pelanggan belum dapat dihapus. Coba lagi beberapa saat lagi.")
	}

	return utils.Success(c, "Pelanggan berhasil dihapus.", nil)
}

// Archive hides a customer from the list and pickers; history stays intact.
func (h *CustomerHandler) Archive(c echo.Context) error {
	return h.setArchived(c, true)
}

// Restore makes an archived customer visible and usable again.
func (h *CustomerHandler) Restore(c echo.Context) error {
	return h.setArchived(c, false)
}

func (h *CustomerHandler) setArchived(c echo.Context, archive bool) error {
	businessID := middlewares.GetBusinessID(c)
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID pelanggan tidak valid.")
	}
	run, message := h.customerService.Restore, "Pelanggan dipulihkan."
	if archive {
		run, message = h.customerService.Archive, "Pelanggan diarsipkan."
	}
	cust, err := run(id, businessID, middlewares.GetUserID(c))
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Pelanggan tidak ditemukan.")
		}
		if errors.Is(err, customerrepo.ErrHasRunningSubscriptions) {
			return utils.Conflict(c, "Pelanggan ini masih punya langganan yang belum dibatalkan. Batalkan langganannya dulu, lalu arsipkan pelanggan.")
		}
		return utils.InternalError(c, "Pelanggan belum dapat diperbarui. Coba lagi beberapa saat lagi.")
	}
	return utils.Success(c, message, cust)
}
