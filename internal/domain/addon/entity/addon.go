package entity

import (
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"platform-service/internal/domain/addon/constant"
	addonvo "platform-service/internal/domain/addon/valueobject"
	domainerr "platform-service/internal/domain/errors"
	pricingvo "platform-service/internal/domain/pricing/valueobject"
)

// Addon adalah tambahan berbayar yang bisa dipasang ke subscription (spec §2.3).
type Addon struct {
	ID           string
	SolutionID   string
	Code         addonvo.AddonCode
	Name         string
	Description  *string
	Price        pricingvo.Price
	Currency     pricingvo.Currency
	BillingCycle pricingvo.BillingCycle
	IsActive     bool
	CreatedAt    time.Time
	UpdatedAt    time.Time
	DeletedAt    *time.Time
}

type NewAddonParams struct {
	SolutionID   string
	Code         string
	Name         string
	Description  *string
	Price        string // kosong → 0
	Currency     string // kosong → IDR
	BillingCycle string // kosong → monthly
	IsActive     *bool  // nil → true
}

func NewAddon(p NewAddonParams, now time.Time) (*Addon, error) {
	code, err := addonvo.NewAddonCode(p.Code)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(p.Name)
	if name == "" || utf8.RuneCountInString(name) > constant.NameMaxLength {
		return nil, domainerr.New(constant.CodeAddonNameInvalid)
	}
	price := pricingvo.ZeroPrice()
	if strings.TrimSpace(p.Price) != "" {
		if price, err = pricingvo.NewPrice(p.Price); err != nil {
			return nil, err
		}
	}
	currency, err := pricingvo.NewCurrency(p.Currency)
	if err != nil {
		return nil, err
	}
	cycle, err := pricingvo.NewBillingCycle(p.BillingCycle)
	if err != nil {
		return nil, err
	}
	active := true
	if p.IsActive != nil {
		active = *p.IsActive
	}

	now = now.UTC()
	return &Addon{
		ID:           uuid.NewString(),
		SolutionID:   p.SolutionID,
		Code:         code,
		Name:         name,
		Description:  trimOptional(p.Description),
		Price:        price,
		Currency:     currency,
		BillingCycle: cycle,
		IsActive:     active,
		CreatedAt:    now,
		UpdatedAt:    now,
	}, nil
}

// EditAddonParams — nil = tidak diubah. Description "" mengosongkan.
type EditAddonParams struct {
	Name         *string
	Description  *string
	Price        *string
	Currency     *string
	BillingCycle *string
	IsActive     *bool
}

// Edit mengubah add-on (code tetap). Bila gagal, a tidak boleh dipakai lagi oleh pemanggil.
func (a *Addon) Edit(e EditAddonParams, now time.Time) error {
	var err error
	if e.Name != nil {
		a.Name = strings.TrimSpace(*e.Name)
		if a.Name == "" || utf8.RuneCountInString(a.Name) > constant.NameMaxLength {
			return domainerr.New(constant.CodeAddonNameInvalid)
		}
	}
	if e.Description != nil {
		a.Description = trimOptional(e.Description)
	}
	if e.Price != nil {
		if a.Price, err = pricingvo.NewPrice(*e.Price); err != nil {
			return err
		}
	}
	if e.Currency != nil {
		if a.Currency, err = pricingvo.NewCurrency(*e.Currency); err != nil {
			return err
		}
	}
	if e.BillingCycle != nil {
		if a.BillingCycle, err = pricingvo.NewBillingCycle(*e.BillingCycle); err != nil {
			return err
		}
	}
	if e.IsActive != nil {
		a.IsActive = *e.IsActive
	}
	a.UpdatedAt = now.UTC()
	return nil
}

// Archive mengarsipkan add-on.
func (a *Addon) Archive(now time.Time) {
	now = now.UTC()
	a.IsActive, a.DeletedAt, a.UpdatedAt = false, &now, now
}

// AddonBenefit adalah nilai satu benefit pada add-on.
type AddonBenefit struct {
	AddonID    string
	BenefitID  string
	SolutionID string
	Value      json.RawMessage
}

func trimOptional(v *string) *string {
	if v == nil {
		return nil
	}
	t := strings.TrimSpace(*v)
	if t == "" {
		return nil
	}
	return &t
}
