package identity

import (
	"errors"

	"pay-langgan/internal/middlewares"
	"pay-langgan/internal/models"
	identityrepo "pay-langgan/internal/repositories/identity"
	identitysvc "pay-langgan/internal/services/identity"
	"pay-langgan/internal/utils"

	"github.com/labstack/echo/v4"
)

type UserHandler struct {
	userService *identitysvc.UserService
}

func NewUserHandler(userService *identitysvc.UserService) *UserHandler {
	return &UserHandler{userService: userService}
}

func (h *UserHandler) List(c echo.Context) error {
	users, err := h.userService.ListBusinessUsers(middlewares.GetBusinessID(c))
	if err != nil {
		return utils.InternalError(c, "Daftar pengguna belum dapat dimuat. Coba lagi beberapa saat lagi.")
	}
	return utils.Success(c, "Daftar pengguna dimuat.", users)
}

func (h *UserHandler) CreateStaff(c echo.Context) error {
	var req models.CreateStaffRequest
	if err := c.Bind(&req); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}

	user, err := h.userService.CreateStaff(middlewares.GetBusinessID(c), req)
	if err != nil {
		switch {
		case errors.Is(err, identitysvc.ErrPasswordLength):
			return utils.BadRequest(c, identitysvc.PasswordLengthMessage)
		case errors.Is(err, utils.ErrBadRequest):
			return utils.BadRequest(c, err.Error())
		case errors.Is(err, utils.ErrConflict):
			return utils.Conflict(c, identitysvc.StaffEmailTakenMessage)
		default:
			return utils.InternalError(c, "Anggota tim belum dapat dibuat. Coba lagi beberapa saat lagi.")
		}
	}
	return utils.SuccessCreated(c, "Anggota tim berhasil dibuat.", user)
}

func (h *UserHandler) UpdateRole(c echo.Context) error {
	var req models.UpdateUserRoleRequest
	if err := c.Bind(&req); err != nil {
		return utils.BadRequest(c, "Data permintaan tidak valid.")
	}
	user, err := h.userService.ChangeRole(c.Request().Context(), middlewares.GetBusinessID(c), middlewares.GetUserID(c), c.Param("id"), req.Role)
	if err != nil {
		return memberError(c, err, "Peran anggota belum dapat diubah.")
	}
	return utils.Success(c, "Peran anggota berhasil diubah", user)
}

func (h *UserHandler) Deactivate(c echo.Context) error {
	user, err := h.userService.Deactivate(c.Request().Context(), middlewares.GetBusinessID(c), middlewares.GetUserID(c), c.Param("id"))
	if err != nil {
		return memberError(c, err, "Akses anggota belum dapat dicabut.")
	}
	return utils.Success(c, "Akses anggota berhasil dicabut", user)
}

func memberError(c echo.Context, err error, fallback string) error {
	switch {
	case errors.Is(err, identityrepo.ErrMemberSelf), errors.Is(err, identityrepo.ErrActorNotAdmin):
		return utils.Forbidden(c, err.Error())
	case errors.Is(err, identityrepo.ErrMemberLastAdmin), errors.Is(err, identityrepo.ErrMemberInactive), errors.Is(err, identityrepo.ErrMemberSameRole):
		return utils.Conflict(c, err.Error())
	case errors.Is(err, utils.ErrNotFound):
		return utils.NotFound(c, "Anggota tim tidak ditemukan.")
	case errors.Is(err, utils.ErrBadRequest):
		return utils.BadRequest(c, "Peran harus admin, sales, atau finance.")
	default:
		return utils.InternalError(c, fallback)
	}
}
