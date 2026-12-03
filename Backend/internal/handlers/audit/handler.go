package audit

import (
	"errors"
	"strings"

	"pay-langgan/internal/middlewares"
	"pay-langgan/internal/models"
	auditsvc "pay-langgan/internal/services/audit"
	"pay-langgan/internal/utils"

	"github.com/labstack/echo/v4"
)

type Handler struct {
	Service *auditsvc.Service
}

// List serves GET /audit-logs?page=&limit=&user_id=&action=a,b&from=&to=.
func (h *Handler) List(c echo.Context) error {
	page, limit, _ := utils.ParsePagination(c)
	if c.QueryParam("limit") == "" {
		limit = 20
	}
	entries, total, filter, err := h.Service.List(middlewares.GetBusinessID(c), auditsvc.Query{
		UserID: c.QueryParam("user_id"), Actions: c.QueryParam("action"),
		From: c.QueryParam("from"), To: c.QueryParam("to"), Page: page, Limit: limit,
	})
	if err != nil {
		if errors.Is(err, utils.ErrBadRequest) {
			return utils.BadRequest(c, strings.TrimPrefix(err.Error(), utils.ErrBadRequest.Error()+": "))
		}
		return utils.InternalError(c, "Aktivitas tim belum dapat dimuat.")
	}
	return utils.SuccessList(c, "Audit logs retrieved successfully", entries, &models.Pagination{Page: filter.Page, Limit: filter.Limit, Total: total})
}
