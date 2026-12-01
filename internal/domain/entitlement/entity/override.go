package entity

import (
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	benefitentity "platform-service/internal/domain/benefit/entity"
	"platform-service/internal/domain/entitlement/constant"
	domainerr "platform-service/internal/domain/errors"
)

// Override menggantikan hasil akhir satu benefit untuk satu company, setelah agregasi plan dan add-on.
type Override struct {
	ID         string
	CompanyID  string
	SolutionID string
	BenefitID  string
	Value      json.RawMessage
	Reason     string
	// ExpiresAt nil = tanpa batas waktu.
	ExpiresAt *time.Time
	CreatedBy *string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// NewOverride memvalidasi nilai terhadap value_type benefit. ExpiresAt harus di masa depan.
func NewOverride(companyID string, b *benefitentity.Benefit, value json.RawMessage, reason string, expiresAt *time.Time, createdBy string, now time.Time) (*Override, error) {
	if err := b.ValidateValue(value); err != nil {
		return nil, err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > constant.ReasonMaxLength {
		return nil, domainerr.New(constant.CodeOverrideReasonRequired)
	}
	now = now.UTC()
	o := &Override{ID: uuid.NewString(), CompanyID: companyID, SolutionID: b.SolutionID, BenefitID: b.ID, Value: value, Reason: reason, CreatedAt: now, UpdatedAt: now}
	if expiresAt != nil {
		e := expiresAt.UTC()
		if !e.After(now) {
			return nil, domainerr.New(constant.CodeOverrideExpired)
		}
		o.ExpiresAt = &e
	}
	if createdBy != "" {
		o.CreatedBy = &createdBy
	}
	return o, nil
}

// ActiveAt — override berlaku pada now.
func (o *Override) ActiveAt(now time.Time) bool {
	return o.ExpiresAt == nil || now.Before(*o.ExpiresAt)
}
