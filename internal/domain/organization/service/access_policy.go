// Package service berisi domain service organisasi.
package service

import (
	"context"
	"errors"

	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/organization/constant"
	"platform-service/internal/domain/organization/repository"
)

// Accessor menggambarkan pemanggil yang ingin mengakses data satu company.
type Accessor struct {
	UserID          string
	ActiveCompanyID string // claim cid token
	IsPlatformAdmin bool
	// ServiceSolutionID terisi bila pemanggil adalah token service (claim sol).
	ServiceSolutionID string
	// SkipGate — operasi yang tetap boleh tanpa langganan: membaca entitlement, langganan, dan company
	// (agar solution tahu alasannya), serta pembersihan (mencabut role, mengeluarkan member).
	SkipGate bool
}

// WithoutGate — lihat SkipGate.
func (a Accessor) WithoutGate() Accessor {
	a.SkipGate = true
	return a
}

// SolutionGate menentukan apakah company boleh memakai solution (subscription/service.Gate).
type SolutionGate interface {
	Allowed(ctx context.Context, companyID, solutionID string) (bool, error)
}

// AccessPolicy menentukan apakah user boleh mengakses data company tertentu.
//
// Aturan (spec §2.7, §2.8 + keputusan Fase 5 & 10):
//   - platform admin: selalu boleh
//   - token service: company boleh memakai solution milik client (gate langganan), kecuali SkipGate
//   - user lain: company harus menjadi company aktif di token (cid), user member active,
//     DAN company berstatus active
type AccessPolicy struct {
	members   repository.CompanyMemberRepository
	companies repository.CompanyRepository
	gate      SolutionGate
}

func NewAccessPolicy(members repository.CompanyMemberRepository, companies repository.CompanyRepository, gate SolutionGate) *AccessPolicy {
	return &AccessPolicy{members: members, companies: companies, gate: gate}
}

func (p *AccessPolicy) EnsureCanAccess(ctx context.Context, a Accessor, companyID string) error {
	if a.IsPlatformAdmin {
		return nil
	}
	if a.ServiceSolutionID != "" {
		if a.SkipGate {
			return nil
		}
		ok, err := p.gate.Allowed(ctx, companyID, a.ServiceSolutionID)
		if err == nil && !ok {
			err = domainerr.New(constant.CodeCompanyAccessDenied)
		}
		return err
	}
	if a.ActiveCompanyID == "" {
		return domainerr.New(constant.CodeCompanyNotSelected)
	}
	if a.ActiveCompanyID != companyID {
		return domainerr.New(constant.CodeCompanyAccessDenied)
	}
	m, err := p.members.Find(ctx, companyID, a.UserID)
	if err != nil {
		var de *domainerr.DomainError
		if errors.As(err, &de) && de.Code == constant.CodeMemberNotFound {
			return domainerr.New(constant.CodeCompanyAccessDenied)
		}
		return err
	}
	if !m.IsActive() {
		return domainerr.New(constant.CodeCompanyAccessDenied)
	}
	// Dicek setelah membership agar status company tidak bocor ke non-member.
	c, err := p.companies.FindByID(ctx, companyID)
	if err != nil {
		return err
	}
	if !c.IsActive() {
		return domainerr.New(constant.CodeCompanyNotActive)
	}
	return nil
}
