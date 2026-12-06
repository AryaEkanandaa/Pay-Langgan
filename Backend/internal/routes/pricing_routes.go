package routes

import (
	"pay-langgan/internal/middlewares"
	"pay-langgan/internal/models"

	"github.com/labstack/echo/v4"
)

// Sales files price changes and follows them; only admins decide.
func registerPricingRoutes(g *echo.Group, h *AllHandlers) {
	request := []echo.MiddlewareFunc{middlewares.RequireTenantUser, middlewares.RequireRoles(models.RoleAdmin, models.RoleSales)}
	decide := []echo.MiddlewareFunc{middlewares.RequireTenantUser, middlewares.RequireRoles(models.RoleAdmin)}

	g.GET("/pricing-approvals", h.Pricing.List, request...)
	g.POST("/pricing-approvals", h.Pricing.Create, request...)
	g.POST("/pricing-approvals/:id/approve", h.Pricing.Approve, decide...)
	g.POST("/pricing-approvals/:id/reject", h.Pricing.Reject, decide...)
}
