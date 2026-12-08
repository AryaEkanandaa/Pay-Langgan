package catalog

import (
	"errors"

	"pay-langgan/internal/middlewares"
	"pay-langgan/internal/models"
	"pay-langgan/internal/services/catalog"
	"pay-langgan/internal/utils"

	"github.com/labstack/echo/v4"
)

type ProductHandler struct {
	productService *catalog.ProductService
}

func NewProductHandler(productService *catalog.ProductService) *ProductHandler {
	return &ProductHandler{productService: productService}
}

func (h *ProductHandler) List(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	page, limit, search := utils.ParsePagination(c)

	products, total, err := h.productService.GetAll(businessID, page, limit, search)
	if err != nil {
		return utils.InternalError(c, "Daftar produk belum dapat dimuat. Coba lagi beberapa saat lagi.")
	}

	return utils.SuccessList(c, "Daftar produk dimuat.", products, &models.Pagination{
		Page: page, Limit: limit, Total: total,
	})
}

func (h *ProductHandler) GetByID(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID produk tidak valid.")
	}

	product, err := h.productService.GetByID(id, businessID)
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Produk tidak ditemukan.")
		}
		return utils.InternalError(c, "Produk belum dapat dimuat. Coba lagi beberapa saat lagi.")
	}

	return utils.Success(c, "Produk dimuat.", product)
}

func (h *ProductHandler) Create(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)

	var req models.CreateProductRequest
	if err := c.Bind(&req); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}

	product, err := h.productService.Create(businessID, req, middlewares.GetUserID(c))
	if err != nil {
		if errors.Is(err, utils.ErrBadRequest) {
			return utils.BadRequest(c, err.Error())
		}
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Layanan tidak ditemukan.")
		}
		return utils.InternalError(c, "Produk belum dapat dibuat. Coba lagi beberapa saat lagi.")
	}

	return utils.SuccessCreated(c, "Produk berhasil dibuat.", product)
}

func (h *ProductHandler) Update(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID produk tidak valid.")
	}

	var req models.UpdateProductRequest
	if err := c.Bind(&req); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}

	product, err := h.productService.Update(id, businessID, req, middlewares.GetUserID(c))
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Produk tidak ditemukan.")
		}
		if errors.Is(err, utils.ErrBadRequest) {
			return utils.BadRequest(c, err.Error())
		}
		return utils.InternalError(c, "Produk belum dapat diperbarui. Coba lagi beberapa saat lagi.")
	}

	return utils.Success(c, "Produk berhasil diperbarui.", product)
}

func (h *ProductHandler) Delete(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID produk tidak valid.")
	}

	err = h.productService.Delete(id, businessID, middlewares.GetUserID(c))
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Produk tidak ditemukan.")
		}
		if errors.Is(err, utils.ErrConflict) {
			return catalogError(c, err, "", "")
		}
		return utils.InternalError(c, "Produk belum dapat dihapus. Coba lagi beberapa saat lagi.")
	}

	return utils.Success(c, "Produk berhasil dihapus.", nil)
}
