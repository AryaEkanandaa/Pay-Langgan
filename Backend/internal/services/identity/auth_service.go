package identity

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"pay-langgan/internal/config"
	"pay-langgan/internal/models"
	"pay-langgan/internal/repositories/identity"
	"pay-langgan/internal/secretvault"
	"pay-langgan/internal/services/ratelimit"
	"pay-langgan/internal/utils"
)

// ErrAccessRevoked is returned by Login for a member whose access an admin
// revoked. Its text is shown on the login page.
var ErrAccessRevoked = errors.New("Akses akun ini telah dicabut oleh admin bisnis Anda.")

// ErrBusinessSuspended is returned by Login and VerifySession when PayLanggan
// suspended the user's business. Its text is shown to the user.
var ErrBusinessSuspended = errors.New("Bisnis ini sedang ditangguhkan. Hubungi PayLanggan untuk informasi lebih lanjut.")

// ErrPasswordLength is returned when a new password is shorter than 8
// characters or longer than bcrypt's 72-byte input. Its text is shown to the
// user. Signup, staff creation, and password reset share the rule.
var ErrPasswordLength = fmt.Errorf("%w: %s", utils.ErrBadRequest, PasswordLengthMessage)

const PasswordLengthMessage = "Gunakan password minimal 8 karakter, maksimal 72 byte."

// ErrEmailTaken is the single answer for an e-mail address that already
// belongs to an account, whether the duplicate is found before the insert or
// by the unique index during a concurrent sign-up.
var ErrEmailTaken = fmt.Errorf("%w: %s", utils.ErrConflict, EmailTakenMessage)

const EmailTakenMessage = "Email ini sudah terdaftar. Masuk dengan akun tersebut atau gunakan email lain."

// StaffEmailTakenMessage is shown to an admin adding a team member whose email already has an account.
const StaffEmailTakenMessage = "Email ini sudah dipakai akun lain. Gunakan email lain untuk anggota tim."

// ValidateNewPassword applies the password rule shared by every form that
// sets a password.
func ValidateNewPassword(password string) error {
	if utf8.RuneCountInString(password) < 8 || len(password) > 72 {
		return ErrPasswordLength
	}
	return nil
}

// Sign-in and sign-up limits. The e-mail bucket stops guessing one account's
// password from many addresses; the IP bucket stops one client trying many
// accounts. Both are kept in the database so every API instance shares them.
var (
	loginIPLimit    = ratelimit.Bucket{Limit: 20, Window: time.Minute}
	loginEmailLimit = ratelimit.Bucket{Limit: 10, Window: 15 * time.Minute}
	signupIPLimit   = ratelimit.Bucket{Limit: 10, Window: time.Hour}
)

// AllowLogin counts one sign-in attempt from ip for email.
func (s *AuthService) AllowLogin(ctx context.Context, ip, email string) (bool, error) {
	buckets := []ratelimit.Bucket{withKey(loginIPLimit, "login:ip:"+ip)}
	if email = strings.ToLower(strings.TrimSpace(email)); email != "" {
		buckets = append(buckets, withKey(loginEmailLimit, "login:email:"+email))
	}
	return s.authRepo.AllowRequests(ctx, buckets...)
}

// AllowSignup counts one sign-up attempt from ip.
func (s *AuthService) AllowSignup(ctx context.Context, ip string) (bool, error) {
	return s.authRepo.AllowRequests(ctx, withKey(signupIPLimit, "signup:ip:"+ip))
}

func withKey(bucket ratelimit.Bucket, key string) ratelimit.Bucket {
	bucket.Key = key
	return bucket
}

var (
	dummyHashOnce sync.Once
	dummyHash     string
)

// checkDummyPassword spends the same bcrypt work as a real comparison, so a
// login for an unknown address takes as long as one with a wrong password.
func checkDummyPassword(password string) {
	dummyHashOnce.Do(func() {
		dummyHash, _ = utils.HashPassword("paylanggan-unknown-account")
	})
	utils.CheckPassword(password, dummyHash)
}

type AuthService struct {
	authRepo *identity.AuthRepository
	cfg      *config.Config
	// vault opens Super Admin TOTP secrets; nil when no key is configured.
	vault *secretvault.Vault
}

func NewAuthService(authRepo *identity.AuthRepository, cfg *config.Config) *AuthService {
	service := &AuthService{authRepo: authRepo, cfg: cfg}
	if cfg != nil {
		service.vault = cfg.SecretVaultOrNil()
	}
	return service
}

func (s *AuthService) Signup(req models.SignupRequest) (*models.AuthResponse, error) {
	req.BusinessName = strings.TrimSpace(req.BusinessName)
	req.Name = strings.TrimSpace(req.Name)
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if req.BusinessName == "" || req.Name == "" || req.Email == "" || req.Password == "" {
		return nil, fmt.Errorf("%w: ada isian wajib yang belum diisi", utils.ErrBadRequest)
	}
	if len(req.BusinessName) > 100 || len(req.Name) > 100 || len(req.Email) > 100 {
		return nil, fmt.Errorf("%w: isian terlalu panjang", utils.ErrBadRequest)
	}
	if _, err := mail.ParseAddress(req.Email); err != nil {
		return nil, fmt.Errorf("%w: email tidak valid", utils.ErrBadRequest)
	}

	if err := ValidateNewPassword(req.Password); err != nil {
		return nil, err
	}

	existingUser, err := s.authRepo.FindUserByEmail(req.Email)
	if err != nil {
		return nil, fmt.Errorf("check email: %w", err)
	}
	if existingUser != nil {
		return nil, ErrEmailTaken
	}

	hashedPassword, err := utils.HashPassword(req.Password)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	business := &models.Business{
		Name: req.BusinessName,
	}

	user := &models.User{
		BusinessID: &business.ID,
		Name:       req.Name,
		Email:      req.Email,
		Password:   hashedPassword,
		Role:       "admin",
	}

	if err := s.authRepo.CreateBusinessAndUserTx(business, user); err != nil {
		if identity.IsDuplicateEmail(err) {
			return nil, ErrEmailTaken
		}
		return nil, fmt.Errorf("create business and user: %w", err)
	}

	token, err := s.issueToken(user.ID, business.ID, user.Email, user.Role, user.PasswordVersion)
	if err != nil {
		return nil, fmt.Errorf("generate token: %w", err)
	}

	return &models.AuthResponse{
		Token: token,
		User: models.UserDTO{
			ID:         user.ID,
			BusinessID: business.ID,
			Name:       user.Name,
			Email:      user.Email,
			Role:       user.Role,
			Active:     true,
		},
		Business: models.BusinessDTO{
			ID:     business.ID,
			Name:   business.Name,
			Status: business.Status,
		},
	}, nil
}

// issueToken records a new session for the user and signs its token.
func (s *AuthService) issueToken(userID, businessID, email, role string, passwordVersion int) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	expiresAt := time.Now().Add(s.cfg.JWTExpiresIn)
	sessionID, err := s.authRepo.CreateSession(ctx, userID, expiresAt)
	if err != nil {
		return "", fmt.Errorf("create session: %w", err)
	}
	return utils.GenerateToken(s.cfg.JWTSecret, expiresAt, sessionID, userID, businessID, email, role, passwordVersion)
}

// Logout ends the session sessionID of the user, or every session of the
// user when all is true.
func (s *AuthService) Logout(ctx context.Context, userID, sessionID string, all bool) error {
	if all {
		_, err := s.authRepo.RevokeAllSessions(ctx, userID)
		return err
	}
	if _, err := uuid.Parse(sessionID); err != nil {
		return nil
	}
	return s.authRepo.RevokeSession(ctx, userID, sessionID)
}

func (s *AuthService) Login(req models.LoginRequest) (*models.LoginResponse, error) {
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if req.Email == "" || req.Password == "" {
		return nil, fmt.Errorf("%w: email dan password wajib diisi", utils.ErrBadRequest)
	}
	if _, err := mail.ParseAddress(req.Email); err != nil {
		return nil, fmt.Errorf("%w: email tidak valid", utils.ErrBadRequest)
	}

	user, err := s.authRepo.FindUserByEmail(req.Email)
	if err != nil {
		return nil, fmt.Errorf("find user: %w", err)
	}
	if user == nil {
		checkDummyPassword(req.Password)
		return nil, utils.ErrUnauthorized
	}

	if !utils.CheckPassword(req.Password, user.Password) {
		return nil, utils.ErrUnauthorized
	}
	// Checked after the password so the message does not reveal which
	// addresses belong to a revoked account.
	if user.DeactivatedAt != nil {
		return nil, ErrAccessRevoked
	}

	if !models.IsValidRole(user.Role) {
		return nil, utils.ErrUnauthorized
	}

	var business *models.Business
	if user.BusinessID != nil {
		business, err = s.authRepo.FindBusinessByID(*user.BusinessID)
		if err != nil {
			return nil, fmt.Errorf("find business: %w", err)
		}
		if business == nil || business.Deleted || !models.IsTenantRole(user.Role) {
			return nil, utils.ErrUnauthorized
		}
		if business.Status == models.BusinessStatusSuspended {
			return nil, ErrBusinessSuspended
		}
	} else if user.Role != string(models.RoleSuperAdmin) {
		return nil, utils.ErrUnauthorized
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		err = s.checkSuperAdminTOTP(ctx, user, req.TOTPCode)
		cancel()
		if err != nil {
			return nil, err
		}
	}

	businessID := ""
	if business != nil {
		businessID = business.ID
	}

	token, err := s.issueToken(user.ID, businessID, user.Email, user.Role, user.PasswordVersion)
	if err != nil {
		return nil, fmt.Errorf("generate token: %w", err)
	}

	return &models.LoginResponse{
		Token: token,
		User: models.UserDTO{
			ID:         user.ID,
			BusinessID: businessID,
			Name:       user.Name,
			Email:      user.Email,
			Role:       user.Role,
			Active:     true,
		},
	}, nil
}

func (s *AuthService) GetMe(userID string, businessID, email, role string) (*models.MeResponse, error) {
	if role == string(models.RoleSuperAdmin) && businessID == "" {
		return &models.MeResponse{
			UserID:     userID,
			BusinessID: businessID,
			Email:      email,
			Role:       role,
		}, nil
	}

	business, err := s.authRepo.FindBusinessByID(businessID)
	if err != nil {
		return nil, fmt.Errorf("find business: %w", err)
	}
	if business == nil {
		return nil, utils.ErrNotFound
	}

	return &models.MeResponse{
		UserID:     userID,
		BusinessID: businessID,
		Email:      email,
		Role:       role,
	}, nil
}
