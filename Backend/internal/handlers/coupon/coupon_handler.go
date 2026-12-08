package coupon

import (
	"errors"

	pricinghttp "pay-langgan/internal/handlers/pricing"
	"pay-langgan/internal/middlewares"
	"pay-langgan/internal/models"
	"pay-langgan/internal/services/coupon"
	pricingsvc "pay-langgan/internal/services/pricing"
	"pay-langgan/internal/utils"

	"github.com/labstack/echo/v4"
)

type CouponHandler struct {
	couponService *coupon.CouponService
	// Approvals keeps sales users' coupons and discount changes waiting for an admin.
	Approvals *pricingsvc.ApprovalService
}

func NewCouponHandler(couponService *coupon.CouponService) *CouponHandler {
	return &CouponHandler{couponService: couponService}
}

func (h *CouponHandler) List(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	page, limit, search := utils.ParsePagination(c)

	coupons, total, err := h.couponService.GetAll(businessID, page, limit, search)
	if err != nil {
		return utils.InternalError(c, "Daftar kupon belum dapat dimuat. Coba lagi beberapa saat lagi.")
	}

	return utils.SuccessList(c, "Daftar kupon dimuat.", coupons, &models.Pagination{
		Page: page, Limit: limit, Total: total,
	})
}

func (h *CouponHandler) GetByID(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID kupon tidak valid.")
	}

	coup, err := h.couponService.GetByID(id, businessID)
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Kupon tidak ditemukan.")
		}
		return utils.InternalError(c, "Kupon belum dapat dimuat. Coba lagi beberapa saat lagi.")
	}

	return utils.Success(c, "Kupon dimuat.", coup)
}

func (h *CouponHandler) Create(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	var req models.CreateCouponRequest
	if err := c.Bind(&req); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}

	if h.Approvals != nil && pricinghttp.NeedsApproval(c) {
		coup, approval, err := h.Approvals.CreateCoupon(businessID, req, middlewares.GetUserID(c))
		if errors.Is(err, utils.ErrConflict) {
			return utils.Conflict(c, "Kode kupon sudah dipakai.")
		}
		if err != nil {
			return pricinghttp.RespondError(c, err, "Kupon tidak ditemukan.", "failed to create coupon")
		}
		return pricinghttp.RespondSaved(c, true, "Coupon created successfully", coup, approval)
	}

	coup, err := h.couponService.Create(businessID, req, middlewares.GetUserID(c))
	if err != nil {
		if errors.Is(err, utils.ErrBadRequest) {
			return utils.BadRequest(c, err.Error())
		}
		if errors.Is(err, utils.ErrConflict) {
			return utils.Conflict(c, "Kode kupon sudah dipakai.")
		}
		return utils.InternalError(c, "Kupon belum dapat dibuat. Coba lagi beberapa saat lagi.")
	}

	return utils.SuccessCreated(c, "Kupon berhasil dibuat.", coup)
}

func (h *CouponHandler) Update(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID kupon tidak valid.")
	}

	var req models.UpdateCouponRequest
	if err := c.Bind(&req); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}

	if h.Approvals != nil && pricinghttp.NeedsApproval(c) {
		coup, approval, err := h.Approvals.UpdateCoupon(id, businessID, req, middlewares.GetUserID(c))
		if errors.Is(err, coupon.ErrRejected) {
			return utils.Conflict(c, err.Error())
		}
		if errors.Is(err, utils.ErrConflict) && pricingsvc.Message(err, "") == "" {
			return utils.Conflict(c, "Kode kupon sudah dipakai.")
		}
		if err != nil {
			return pricinghttp.RespondError(c, err, "Kupon tidak ditemukan.", "failed to update coupon")
		}
		return pricinghttp.RespondSaved(c, false, "Coupon updated successfully", coup, approval)
	}

	coup, err := h.couponService.Update(id, businessID, req, middlewares.GetUserID(c))
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Kupon tidak ditemukan.")
		}
		if errors.Is(err, coupon.ErrRejected) {
			return utils.Conflict(c, err.Error())
		}
		if errors.Is(err, utils.ErrBadRequest) {
			return utils.BadRequest(c, err.Error())
		}
		if errors.Is(err, utils.ErrConflict) {
			return utils.Conflict(c, "Kode kupon sudah dipakai.")
		}
		return utils.InternalError(c, "Kupon belum dapat diperbarui. Coba lagi beberapa saat lagi.")
	}

	return utils.Success(c, "Kupon berhasil diperbarui.", coup)
}

func (h *CouponHandler) Delete(c echo.Context) error {
	businessID := middlewares.GetBusinessID(c)
	id, err := utils.ParseID(c.Param("id"))
	if err != nil {
		return utils.BadRequest(c, "ID kupon tidak valid.")
	}

	err = h.couponService.Delete(id, businessID, middlewares.GetUserID(c))
	if err != nil {
		if errors.Is(err, utils.ErrNotFound) {
			return utils.NotFound(c, "Kupon tidak ditemukan.")
		}
		return utils.InternalError(c, "Kupon belum dapat dihapus. Coba lagi beberapa saat lagi.")
	}

	return utils.Success(c, "Kupon berhasil dihapus.", nil)
}
