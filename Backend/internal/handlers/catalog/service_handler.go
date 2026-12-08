package catalog

import (
	"errors"

	"pay-langgan/internal/middlewares"
	"pay-langgan/internal/models"
	"pay-langgan/internal/services/catalog"
	"pay-langgan/internal/utils"

	"github.com/labstack/echo/v4"
)

type ServiceHandler struct {
	serviceService *catalog.ServiceService
}

func NewServiceHandler(serviceService *catalog.ServiceService) *ServiceHandler {
	return &ServiceHandler{serviceService: serviceService}
}

func (h *ServiceHandler) List(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	page, limit, search := utils.ParsePagination(c)

	services, total, err := h.serviceService.GetAll(businessID, page, limit, search)
	if err != nil {
		return utils.InternalError(c, "Daftar layanan belum dapat dimuat. Coba lagi beberapa saat lagi.")
	}

	return utils.SuccessList(c, "Daftar layanan dimuat.", services, &models.Pagination{
		Page: page, Limit: limit, Total: total,
	})
}

func (h *ServiceHandler) GetByID(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID layanan tidak valid.")
	}

	service, err := h.serviceService.GetByID(id, businessID)
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Layanan tidak ditemukan.")
		}
		return utils.InternalError(c, "Layanan belum dapat dimuat. Coba lagi beberapa saat lagi.")
	}

	return utils.Success(c, "Layanan dimuat.", service)
}

func (h *ServiceHandler) Create(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)

	var req models.CreateServiceRequest
	if err := c.Bind(&req); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}

	service, err := h.serviceService.Create(businessID, req, middlewares.GetUserID(c))
	if err != nil {
		if errors.Is(err, utils.ErrBadRequest) {
			return utils.BadRequest(c, err.Error())
		}
		return utils.InternalError(c, "Layanan belum dapat dibuat. Coba lagi beberapa saat lagi.")
	}

	return utils.SuccessCreated(c, "Layanan berhasil dibuat.", service)
}

func (h *ServiceHandler) Update(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID layanan tidak valid.")
	}

	var req models.UpdateServiceRequest
	if err := c.Bind(&req); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}

	service, err := h.serviceService.Update(id, businessID, req, middlewares.GetUserID(c))
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Layanan tidak ditemukan.")
		}
		if errors.Is(err, utils.ErrBadRequest) {
			return utils.BadRequest(c, err.Error())
		}
		return utils.InternalError(c, "Layanan belum dapat diperbarui. Coba lagi beberapa saat lagi.")
	}

	return utils.Success(c, "Layanan berhasil diperbarui.", service)
}

func (h *ServiceHandler) Delete(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID layanan tidak valid.")
	}

	err = h.serviceService.Delete(id, businessID, middlewares.GetUserID(c))
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Layanan tidak ditemukan.")
		}
		if errors.Is(err, utils.ErrConflict) {
			return catalogError(c, err, "", "")
		}
		return utils.InternalError(c, "Layanan belum dapat dihapus. Coba lagi beberapa saat lagi.")
	}

	return utils.Success(c, "Layanan berhasil dihapus.", nil)
}
