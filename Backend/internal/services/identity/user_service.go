package identity

import (
	"context"
	"fmt"
	"net/mail"
	"strings"

	"pay-langgan/internal/models"
	identityrepo "pay-langgan/internal/repositories/identity"
	"pay-langgan/internal/utils"
)

type UserService struct {
	userRepo *identityrepo.UserRepository
}

func NewUserService(userRepo *identityrepo.UserRepository) *UserService {
	return &UserService{userRepo: userRepo}
}

func (s *UserService) ListBusinessUsers(businessID string) ([]models.UserDTO, error) {
	users, err := s.userRepo.FindAllByBusinessID(businessID)
	if err != nil {
		return nil, err
	}

	result := make([]models.UserDTO, 0, len(users))
	for _, user := range users {
		result = append(result, toUserDTO(&user))
	}
	return result, nil
}

func (s *UserService) CreateStaff(businessID string, req models.CreateStaffRequest) (*models.UserDTO, error) {
	req.Name = strings.TrimSpace(req.Name)
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.Role = strings.ToLower(strings.TrimSpace(req.Role))

	if businessID == "" || req.Name == "" || req.Email == "" || req.Password == "" || req.Role == "" {
		return nil, fmt.Errorf("%w: ada isian wajib yang belum diisi", utils.ErrBadRequest)
	}
	if len(req.Name) > 100 || len(req.Email) > 100 {
		return nil, fmt.Errorf("%w: isian terlalu panjang", utils.ErrBadRequest)
	}
	if _, err := mail.ParseAddress(req.Email); err != nil {
		return nil, fmt.Errorf("%w: email tidak valid", utils.ErrBadRequest)
	}
	if err := ValidateNewPassword(req.Password); err != nil {
		return nil, err
	}
	if !models.IsStaffRole(req.Role) {
		return nil, fmt.Errorf("%w: di sini hanya bisa menambah anggota sales atau finance", utils.ErrBadRequest)
	}

	existing, err := s.userRepo.FindByEmail(req.Email)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, ErrEmailTaken
	}

	hashedPassword, err := utils.HashPassword(req.Password)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	user := &models.User{
		BusinessID: &businessID,
		Name:       req.Name,
		Email:      req.Email,
		Password:   hashedPassword,
		Role:       req.Role,
	}
	// FindByEmail runs under the tenant's RLS and cannot see accounts of
	// other businesses; the unique index still catches those.
	if err := s.userRepo.Create(user); err != nil {
		if identityrepo.IsDuplicateEmail(err) {
			return nil, ErrEmailTaken
		}
		return nil, err
	}

	dto := toUserDTO(user)
	return &dto, nil
}

func (s *UserService) ChangeRole(ctx context.Context, businessID, actorID, targetID, role string) (*models.UserDTO, error) {
	role = strings.ToLower(strings.TrimSpace(role))
	if !models.IsTenantRole(role) {
		return nil, fmt.Errorf("%w: peran harus admin, sales, atau finance", utils.ErrBadRequest)
	}
	user, err := s.userRepo.ChangeMember(ctx, businessID, actorID, targetID, identityrepo.MemberChange{Role: role})
	if err != nil {
		return nil, err
	}
	dto := toUserDTO(user)
	return &dto, nil
}

func (s *UserService) Deactivate(ctx context.Context, businessID, actorID, targetID string) (*models.UserDTO, error) {
	user, err := s.userRepo.ChangeMember(ctx, businessID, actorID, targetID, identityrepo.MemberChange{Deactivate: true})
	if err != nil {
		return nil, err
	}
	dto := toUserDTO(user)
	return &dto, nil
}

func toUserDTO(user *models.User) models.UserDTO {
	businessID := ""
	if user.BusinessID != nil {
		businessID = *user.BusinessID
	}
	return models.UserDTO{
		ID:            user.ID,
		BusinessID:    businessID,
		Name:          user.Name,
		Email:         user.Email,
		Role:          user.Role,
		Active:        user.DeactivatedAt == nil,
		DeactivatedAt: user.DeactivatedAt,
	}
}
