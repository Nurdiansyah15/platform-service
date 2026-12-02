package entity

import (
	"strings"
	"time"

	"github.com/google/uuid"

	"platform-service/internal/domain/authsession/constant"
	domainerr "platform-service/internal/domain/errors"
)

// AuthSession adalah satu sesi login user pada satu solution (spec §2.7).
type AuthSession struct {
	ID         string
	UserID     string
	SolutionID string
	CompanyID  *string // company aktif; nil sebelum user memilih company
	// BranchID — cabang aktif (claim bid); nil = seluruh company. Hanya terisi bersama CompanyID.
	// Memilih cabang mengunci sesi ke cabang itu; solution mempersempit data dengannya.
	BranchID *string
	// ParentSessionID — sesi console asal bila sesi dibuat lewat SSO; logout sesi induk
	// ikut mencabut sesi ini.
	ParentSessionID  *string
	RefreshTokenHash string
	UserAgent        *string
	IPAddress        *string
	ExpiresAt        time.Time
	LastUsedAt       *time.Time
	RevokedAt        *time.Time
	CreatedAt        time.Time
}

type NewAuthSessionParams struct {
	UserID           string
	SolutionID       string
	CompanyID        *string
	BranchID         *string
	ParentSessionID  *string
	RefreshTokenHash string
	UserAgent        string
	IPAddress        string
	TTL              time.Duration
}

func NewAuthSession(p NewAuthSessionParams, now time.Time) (*AuthSession, error) {
	if p.UserID == "" || p.SolutionID == "" || p.RefreshTokenHash == "" || p.TTL <= 0 ||
		(p.BranchID != nil && p.CompanyID == nil) {
		return nil, domainerr.New(constant.CodeSessionInvalid)
	}
	now = now.UTC()
	return &AuthSession{
		ID:               uuid.NewString(),
		UserID:           p.UserID,
		SolutionID:       p.SolutionID,
		CompanyID:        p.CompanyID,
		BranchID:         p.BranchID,
		ParentSessionID:  p.ParentSessionID,
		RefreshTokenHash: p.RefreshTokenHash,
		UserAgent:        optional(p.UserAgent),
		IPAddress:        optional(p.IPAddress),
		ExpiresAt:        now.Add(p.TTL),
		CreatedAt:        now,
	}, nil
}

// EnsureUsable menolak sesi yang sudah di-revoke atau kedaluwarsa.
func (s *AuthSession) EnsureUsable(now time.Time) error {
	if s.RevokedAt != nil {
		return domainerr.New(constant.CodeSessionRevoked)
	}
	if !now.Before(s.ExpiresAt) {
		return domainerr.New(constant.CodeSessionExpired)
	}
	return nil
}

// Rotate mengganti refresh token (hash) dan memperpanjang masa berlaku (sliding).
// Mengembalikan hash lama untuk compare-and-swap di repository.
func (s *AuthSession) Rotate(newHash string, ttl time.Duration, now time.Time) (previousHash string, err error) {
	if err := s.EnsureUsable(now); err != nil {
		return "", err
	}
	if newHash == "" || ttl <= 0 {
		return "", domainerr.New(constant.CodeSessionInvalid)
	}
	now = now.UTC()
	previousHash = s.RefreshTokenHash
	s.RefreshTokenHash = newHash
	s.ExpiresAt = now.Add(ttl)
	s.LastUsedAt = &now
	return previousHash, nil
}

// SwitchCompany mengganti company aktif sesi. Refresh token ikut di-rotate agar
// token lama (dengan cid lama) tidak bisa ditukar lagi.
func (s *AuthSession) SwitchCompany(companyID, newHash string, ttl time.Duration, now time.Time) (previousHash string, err error) {
	previousHash, err = s.Rotate(newHash, ttl, now)
	if err != nil {
		return "", err
	}
	s.CompanyID = &companyID
	s.BranchID = nil // cabang milik company lama
	return previousHash, nil
}

// SwitchBranch mengganti cabang aktif (nil = seluruh company) pada company aktif. Refresh token
// ikut di-rotate agar token lama (dengan bid lama) tidak bisa ditukar lagi.
func (s *AuthSession) SwitchBranch(branchID *string, newHash string, ttl time.Duration, now time.Time) (previousHash string, err error) {
	if branchID != nil && s.CompanyID == nil {
		return "", domainerr.New(constant.CodeCompanyNotSelectedForBranch)
	}
	previousHash, err = s.Rotate(newHash, ttl, now)
	if err != nil {
		return "", err
	}
	s.BranchID = branchID
	return previousHash, nil
}

// DetachCompany melepas sesi dari company aktif (member / company tidak lagi active), beserta cabangnya.
func (s *AuthSession) DetachCompany() {
	s.CompanyID = nil
	s.BranchID = nil
}

// DetachBranch melepas sesi dari cabang aktif (cabang dihapus atau tidak lagi boleh dipilih).
func (s *AuthSession) DetachBranch() {
	s.BranchID = nil
}

// Revoke mengakhiri sesi. Idempotent: sesi yang sudah revoked tidak berubah.
func (s *AuthSession) Revoke(now time.Time) {
	if s.RevokedAt != nil {
		return
	}
	t := now.UTC()
	s.RevokedAt = &t
}

func optional(v string) *string {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	return &v
}
