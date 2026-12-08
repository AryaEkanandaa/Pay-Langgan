package identity

import (
	"errors"

	"pay-langgan/internal/models"
	"pay-langgan/internal/repositories/identity"
	"pay-langgan/internal/services/billing"
	"pay-langgan/internal/utils"
)

// ErrInvalidLogoURL rejects a logo that email clients cannot load, such as an
// image embedded as data: (logos are uploaded through /businesses/me/logo).
var ErrInvalidLogoURL = errors.New("logo harus diunggah, atau berupa URL HTTPS publik berformat PNG/JPG")

func invoiceSettings(meta models.JSONMap) map[string]interface{} {
	settings, _ := meta["invoice"].(map[string]interface{})
	return settings
}

// KeepInvoiceLogo checks the logo in new settings against the stored ones. The
// stored logo (and its size) is kept as is; a new value must be empty or a
// public HTTPS image URL.
func KeepInvoiceLogo(stored, next models.JSONMap) error {
	nextSettings := invoiceSettings(next)
	if nextSettings == nil {
		return nil
	}
	storedSettings := invoiceSettings(stored)
	nextLogo, _ := nextSettings["logo_url"].(string)
	storedLogo, _ := storedSettings["logo_url"].(string)
	if nextLogo == storedLogo {
		for _, key := range []string{"logo_width", "logo_height"} {
			if value, ok := storedSettings[key]; ok {
				nextSettings[key] = value
			} else {
				delete(nextSettings, key)
			}
		}
		return nil
	}
	if nextLogo != "" && !billing.ValidEmailLogoURL(nextLogo) {
		return ErrInvalidLogoURL
	}
	// A pasted URL has no known size; templates fit it into the logo box.
	delete(nextSettings, "logo_width")
	delete(nextSettings, "logo_height")
	return nil
}

type BusinessService struct {
	businessRepo *identity.BusinessRepository
}

func NewBusinessService(businessRepo *identity.BusinessRepository) *BusinessService {
	return &BusinessService{businessRepo: businessRepo}
}

func (s *BusinessService) GetMyBusiness(businessID string) (*models.Business, error) {
	business, err := s.businessRepo.FindByID(businessID)
	if err != nil {
		return nil, err
	}
	if business == nil {
		return nil, utils.ErrNotFound
	}
	return business, nil
}

func (s *BusinessService) UpdateMyBusiness(businessID string, req models.UpdateBusinessRequest) error {
	business, err := s.businessRepo.FindByID(businessID)
	if err != nil {
		return err
	}
	if business == nil {
		return utils.ErrNotFound
	}

	if req.Name != "" {
		business.Name = req.Name
	}
	if req.Meta != nil {
		if err = KeepInvoiceLogo(business.Meta, req.Meta); err != nil {
			return err
		}
		if err = billing.ValidateEmailCopy(invoiceSettings(req.Meta)); err != nil {
			return err
		}
		business.Meta = req.Meta
	}

	return s.businessRepo.Update(business)
}
