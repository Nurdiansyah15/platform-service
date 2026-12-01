package entitlement

import (
	"context"
	"time"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	"platform-service/internal/app/principal"
	auditconstant "platform-service/internal/domain/audit/constant"
	benefitconstant "platform-service/internal/domain/benefit/constant"
	benefitentity "platform-service/internal/domain/benefit/entity"
	benefitrepo "platform-service/internal/domain/benefit/repository"
	ententity "platform-service/internal/domain/entitlement/entity"
	entrepo "platform-service/internal/domain/entitlement/repository"
	domainerr "platform-service/internal/domain/errors"
	orgrepo "platform-service/internal/domain/organization/repository"
	solutionrepo "platform-service/internal/domain/solution/repository"
	subevent "platform-service/internal/domain/subscription/event"
)

type OverrideDeps struct {
	Tx        port.Transactor
	Outbox    port.EventOutbox
	Audit     port.AuditLog
	Overrides entrepo.OverrideRepository
	Benefits  benefitrepo.BenefitRepository
	Companies orgrepo.CompanyRepository
	Solutions solutionrepo.SolutionRepository
}

// OverrideUseCase mengelola penyesuaian benefit per company.
type OverrideUseCase struct {
	deps OverrideDeps
	now  func() time.Time
}

func NewOverrideUseCase(deps OverrideDeps) *OverrideUseCase {
	return &OverrideUseCase{deps: deps, now: time.Now}
}

// List menampilkan override company, termasuk yang sudah berakhir.
//
// Required — auth: user (platform admin) | scope: -
func (uc *OverrideUseCase) List(ctx context.Context, companyID, solutionID string) ([]dto.OverrideResponse, error) {
	if err := uc.ensureTarget(ctx, companyID, solutionID); err != nil {
		return nil, mapEntitlementDomainError(err)
	}
	items, err := uc.deps.Overrides.List(ctx, companyID, solutionID)
	if err != nil {
		return nil, mapEntitlementDomainError(err)
	}
	benefits, err := uc.deps.Benefits.ListBySolution(ctx, solutionID)
	if err != nil {
		return nil, mapEntitlementDomainError(err)
	}
	byID := make(map[string]*benefitentity.Benefit, len(benefits))
	for _, b := range benefits {
		byID[b.ID] = b
	}
	out := make([]dto.OverrideResponse, 0, len(items))
	for _, o := range items {
		out = append(out, uc.toResponse(o, byID[o.BenefitID]))
	}
	return out, nil
}

// Set memasang override satu benefit; yang lama digantikan.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *OverrideUseCase) Set(ctx context.Context, actor *principal.Principal, companyID, solutionID, code string, req dto.SetOverrideRequest) (*dto.OverrideResponse, error) {
	b, err := uc.target(ctx, companyID, solutionID, code)
	if err != nil {
		return nil, mapEntitlementDomainError(err)
	}
	if !b.IsActive() {
		return nil, mapEntitlementDomainError(domainerr.New(benefitconstant.CodeBenefitDeprecated))
	}
	o, err := ententity.NewOverride(companyID, b, req.Value, req.Reason, req.ExpiresAt, actor.UserID, uc.now())
	if err != nil {
		return nil, mapEntitlementDomainError(err)
	}
	err = uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		if err := uc.deps.Overrides.Upsert(ctx, o); err != nil {
			return err
		}
		return uc.record(ctx, auditconstant.ActionOverrideSet, companyID, b, map[string]any{"value": o.Value, "reason": o.Reason, "expires_at": o.ExpiresAt})
	})
	if err != nil {
		return nil, mapEntitlementDomainError(err)
	}
	resp := uc.toResponse(o, b)
	return &resp, nil
}

// Remove melepas override; hak kembali mengikuti plan dan add-on.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *OverrideUseCase) Remove(ctx context.Context, companyID, solutionID, code string) error {
	b, err := uc.target(ctx, companyID, solutionID, code)
	if err != nil {
		return mapEntitlementDomainError(err)
	}
	err = uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		if err := uc.deps.Overrides.Delete(ctx, companyID, b.ID); err != nil {
			return err
		}
		return uc.record(ctx, auditconstant.ActionOverrideRemoved, companyID, b, map[string]any{})
	})
	if err != nil {
		return mapEntitlementDomainError(err)
	}
	return nil
}

func (uc *OverrideUseCase) record(ctx context.Context, action, companyID string, b *benefitentity.Benefit, meta map[string]any) error {
	meta["code"] = b.Code.Value()
	if err := uc.deps.Audit.Record(ctx, port.AuditEntry{
		Action: action, CompanyID: &companyID, SolutionID: &b.SolutionID, TargetType: auditconstant.TargetBenefit, TargetID: b.ID, Metadata: meta,
	}); err != nil {
		return err
	}
	return uc.deps.Outbox.Append(ctx, port.OutboxEvent{
		EventType: subevent.TypeEntitlementChanged, CompanyID: &companyID, SolutionID: &b.SolutionID,
		Payload: subevent.EntitlementChangedPayload{CompanyID: companyID, SolutionID: b.SolutionID, Reason: "override_changed", OccurredAt: uc.now().UTC()},
	})
}

func (uc *OverrideUseCase) ensureTarget(ctx context.Context, companyID, solutionID string) error {
	if _, err := uc.deps.Companies.FindByID(ctx, companyID); err != nil {
		return err
	}
	_, err := uc.deps.Solutions.FindByID(ctx, solutionID)
	return err
}

func (uc *OverrideUseCase) target(ctx context.Context, companyID, solutionID, code string) (*benefitentity.Benefit, error) {
	if err := uc.ensureTarget(ctx, companyID, solutionID); err != nil {
		return nil, err
	}
	return uc.deps.Benefits.FindByCode(ctx, solutionID, code)
}

func (uc *OverrideUseCase) toResponse(o *ententity.Override, b *benefitentity.Benefit) dto.OverrideResponse {
	return dto.OverrideResponse{
		BenefitID: o.BenefitID, BenefitCode: b.Code.Value(), Name: b.Name, Value: o.Value, Reason: o.Reason, ExpiresAt: o.ExpiresAt,
		Active: o.ActiveAt(uc.now()), CreatedBy: o.CreatedBy, CreatedAt: o.CreatedAt, UpdatedAt: o.UpdatedAt,
	}
}
