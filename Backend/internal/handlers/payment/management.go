package payment

import (
	"github.com/labstack/echo/v4"
	"pay-langgan/internal/middlewares"
	"pay-langgan/internal/models"
	service "pay-langgan/internal/services/payment"
	"pay-langgan/internal/utils"
)

func (h *CheckoutHandler) History(c echo.Context) error {
	page, limit, _ := utils.ParsePagination(c)
	ids := []string{"", ""}
	for i, key := range []string{"invoice_id", "subscription_id"} {
		if value := c.QueryParam(key); value != "" {
			id, err := utils.ParseID(value)
			if err != nil {
				return utils.BadRequest(c, "Parameter "+key+" tidak valid.")
			}
			ids[i] = id
		}
	}
	items, total, err := h.service.PaymentHistory(c.Request().Context(), middlewares.GetBusinessID(c), ids[0], ids[1], page, limit, c.QueryParam("status"))
	if err != nil {
		return checkoutError(c, err)
	}
	return utils.SuccessList(c, "Riwayat pembayaran dimuat.", items, &models.Pagination{Page: page, Limit: limit, Total: total})
}

func (h *CheckoutHandler) Methods(c echo.Context) error {
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID pelanggan tidak valid.")
	}
	items, err := h.service.PaymentMethods(c.Request().Context(), middlewares.GetBusinessID(c), id)
	if err != nil {
		return checkoutError(c, err)
	}
	return utils.Success(c, "Metode pembayaran dimuat.", items)
}

func (h *CheckoutHandler) GetAutopay(c echo.Context) error {
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID langganan tidak valid.")
	}
	settings, err := h.service.AutopaySettings(c.Request().Context(), id, middlewares.GetBusinessID(c))
	if err != nil {
		return checkoutError(c, err)
	}
	return utils.Success(c, "Pengaturan autopay dimuat.", settings)
}

func (h *CheckoutHandler) SetAutopay(c echo.Context) error {
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID langganan tidak valid.")
	}
	var request service.AutopayRequest
	if err := c.Bind(&request); err != nil {
		return utils.BadRequest(c, "Permintaan autopay tidak valid.")
	}
	settings, err := h.service.SetAutopay(c.Request().Context(), id, middlewares.GetBusinessID(c), middlewares.GetUserID(c), request)
	if err != nil {
		return checkoutError(c, err)
	}
	return utils.Success(c, "Pengaturan autopay disimpan.", settings)
}
