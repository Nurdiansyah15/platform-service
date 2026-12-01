package addon

import (
	"context"
	"encoding/json"
	"time"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	"platform-service/internal/app/principal"
	"platform-service/internal/domain/addon/constant"
	"platform-service/internal/domain/addon/entity"
	addonrepo "platform-service/internal/domain/addon/repository"
	auditconstant "platform-service/internal/domain/audit/constant"
	benefitrepo "platform-service/internal/domain/benefit/repository"
	benefitservice "platform-service/internal/domain/benefit/service"
	domainerr "platform-service/internal/domain/errors"
	pricingvo "platform-service/internal/domain/pricing/valueobject"
	solutionconstant "platform-service/internal/domain/solution/constant"
	solutionrepo "platform-service/internal/domain/solution/repository"
)

type AddonDeps struct {
	Audit         port.AuditLog
	Tx            port.Transactor
	Addons        addonrepo.AddonRepository
	AddonBenefits addonrepo.AddonBenefitRepository
	Benefits      benefitrepo.BenefitRepository
	Solutions     solutionrepo.SolutionRepository
	Query         port.AddonQueryReadModel
}

type AddonUseCase struct {
	deps      AddonDeps
	validator *benefitservice.AssignmentValidator
	now       func() time.Time
}

func NewAddonUseCase(deps AddonDeps) *AddonUseCase {
	return &AddonUseCase{deps: deps, validator: benefitservice.NewAssignmentValidator(deps.Benefits), now: time.Now}
}

// Create menambah add-on pada solution.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *AddonUseCase) Create(ctx context.Context, solutionID string, req dto.CreateAddonRequest) (*dto.AddonResponse, error) {
	if _, err := uc.deps.Solutions.FindByID(ctx, solutionID); err != nil {
		return nil, mapAddonDomainError(err)
	}
	price, err := pricingvo.ParsePriceJSON(req.Price)
	if err != nil {
		return nil, mapAddonDomainError(err)
	}
	a, err := entity.NewAddon(entity.NewAddonParams{
		SolutionID:   solutionID,
		Code:         req.Code,
		Name:         req.Name,
		Description:  req.Description,
		Price:        price,
		Currency:     req.Currency,
		BillingCycle: req.BillingCycle,
		IsActive:     req.IsActive,
	}, uc.now())
	if err != nil {
		return nil, mapAddonDomainError(err)
	}
	err = uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		if err := uc.deps.Addons.Save(ctx, a); err != nil {
			return err
		}
		return uc.audit(ctx, auditconstant.ActionAddonCreated, a, auditDetail(a))
	})
	if err != nil {
		return nil, mapAddonDomainError(err)
	}
	resp := toAddonResponse(a)
	return &resp, nil
}

// List menampilkan add-on solution. Non-admin hanya melihat add-on aktif dari solution aktif.
//
// Required — auth: user / service (token valid apa pun) | scope: -
func (uc *AddonUseCase) List(ctx context.Context, actor *principal.Principal, solutionID string, req dto.ListAddonQuery) ([]dto.AddonResponse, dto.Meta, error) {
	if err := uc.ensureSolutionVisible(ctx, actor, solutionID); err != nil {
		return nil, dto.Meta{}, err
	}
	isActive := req.IsActive
	if !isPlatformAdmin(actor) {
		active := true
		isActive = &active
	}
	items, meta, err := uc.deps.Query.ListAddons(ctx, port.AddonListReadQuery{
		SolutionID: solutionID, IsActive: isActive, BillingCycle: req.BillingCycle, Search: req.Search,
		PaginationParams: req.PaginationParams,
	})
	if err != nil {
		return nil, dto.Meta{}, mapAddonDomainError(err)
	}
	out := make([]dto.AddonResponse, 0, len(items))
	for _, it := range items {
		out = append(out, dto.AddonResponse{
			ID: it.ID, SolutionID: it.SolutionID, Code: it.Code, Name: it.Name, Description: it.Description,
			Price: it.Price, Currency: it.Currency, BillingCycle: it.BillingCycle, IsActive: it.IsActive,
			CreatedAt: it.CreatedAt, UpdatedAt: it.UpdatedAt,
		})
	}
	return out, meta, nil
}

// Get mengambil detail add-on. Yang tidak boleh dilihat dilaporkan tidak ditemukan.
//
// Required — auth: user / service (token valid apa pun) | scope: -
func (uc *AddonUseCase) Get(ctx context.Context, actor *principal.Principal, addonID string) (*dto.AddonResponse, error) {
	a, err := uc.visible(ctx, actor, addonID)
	if err != nil {
		return nil, err
	}
	resp := toAddonResponse(a)
	return &resp, nil
}

// Update mengubah add-on. Subscription berjalan tidak terpengaruh.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *AddonUseCase) Update(ctx context.Context, addonID string, req dto.UpdateAddonRequest) (*dto.AddonResponse, error) {
	price, err := pricingvo.ParsePriceJSON(req.Price)
	if err != nil {
		return nil, mapAddonDomainError(err)
	}
	params := entity.EditAddonParams{
		Name: req.Name, Description: req.Description, Currency: req.Currency, BillingCycle: req.BillingCycle, IsActive: req.IsActive,
	}
	if price != "" {
		params.Price = &price
	}
	var resp dto.AddonResponse
	err = uc.withAddon(ctx, addonID, func(ctx context.Context, a *entity.Addon) error {
		if err := a.Edit(params, uc.now()); err != nil {
			return err
		}
		if err := uc.deps.Addons.Save(ctx, a); err != nil {
			return err
		}
		resp = toAddonResponse(a)
		return uc.audit(ctx, auditconstant.ActionAddonUpdated, a, auditDetail(a))
	})
	if err != nil {
		return nil, mapAddonDomainError(err)
	}
	return &resp, nil
}

// Archive mengarsipkan add-on. Ditolak bila masih terpasang di subscription live.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *AddonUseCase) Archive(ctx context.Context, addonID string) error {
	err := uc.withAddon(ctx, addonID, func(ctx context.Context, a *entity.Addon) error {
		used, err := uc.deps.Addons.HasLiveSubscription(ctx, a.ID)
		if err != nil {
			return err
		}
		if used {
			return domainerr.New(constant.CodeAddonInUse)
		}
		a.Archive(uc.now())
		if err := uc.deps.Addons.Save(ctx, a); err != nil {
			return err
		}
		return uc.audit(ctx, auditconstant.ActionAddonArchived, a, nil)
	})
	if err != nil {
		return mapAddonDomainError(err)
	}
	return nil
}

// visible memuat add-on yang boleh dilihat actor (lihat List).
func (uc *AddonUseCase) visible(ctx context.Context, actor *principal.Principal, addonID string) (*entity.Addon, error) {
	a, err := uc.deps.Addons.FindByID(ctx, addonID)
	if err != nil {
		return nil, mapAddonDomainError(err)
	}
	if !isPlatformAdmin(actor) && (!a.IsActive || uc.ensureSolutionVisible(ctx, actor, a.SolutionID) != nil) {
		return nil, mapAddonDomainError(domainerr.New(constant.CodeAddonNotFound))
	}
	return a, nil
}

// ListBenefits menampilkan nilai benefit pada add-on.
//
// Required — auth: user / service (token valid apa pun) | scope: -
func (uc *AddonUseCase) ListBenefits(ctx context.Context, actor *principal.Principal, addonID string) ([]dto.AssignedBenefitResponse, error) {
	a, err := uc.visible(ctx, actor, addonID)
	if err != nil {
		return nil, err
	}
	items, err := uc.deps.Query.ListAddonBenefits(ctx, a.ID)
	if err != nil {
		return nil, mapAddonDomainError(err)
	}
	return toAssignedBenefitResponses(items), nil
}

// ReplaceBenefits mengganti seluruh benefit add-on (replace-all, idempotent). Tidak
// memengaruhi subscription berjalan karena entitlement dihitung dari snapshot.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *AddonUseCase) ReplaceBenefits(ctx context.Context, addonID string, req dto.ReplaceBenefitsRequest) ([]dto.AssignedBenefitResponse, error) {
	return uc.changeBenefits(ctx, addonID, func(ctx context.Context, a *entity.Addon) (map[string]any, error) {
		rows, err := uc.validate(ctx, a, req.Benefits)
		if err != nil {
			return nil, err
		}
		values := make(map[string]json.RawMessage, len(rows))
		for _, r := range rows {
			values[r.BenefitID] = r.Value
		}
		return map[string]any{"replaced": values}, uc.deps.AddonBenefits.ReplaceAll(ctx, a.ID, rows)
	})
}

// SetBenefit memasang atau mengganti nilai satu benefit.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *AddonUseCase) SetBenefit(ctx context.Context, addonID, benefitID string, req dto.SetBenefitValueRequest) ([]dto.AssignedBenefitResponse, error) {
	return uc.changeBenefits(ctx, addonID, func(ctx context.Context, a *entity.Addon) (map[string]any, error) {
		rows, err := uc.validate(ctx, a, []dto.BenefitValueInput{{BenefitID: benefitID, Value: req.Value}})
		if err != nil {
			return nil, err
		}
		return map[string]any{"benefit_id": benefitID, "value": rows[0].Value}, uc.deps.AddonBenefits.Set(ctx, rows[0])
	})
}

// RemoveBenefit melepas satu benefit.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *AddonUseCase) RemoveBenefit(ctx context.Context, addonID, benefitID string) ([]dto.AssignedBenefitResponse, error) {
	return uc.changeBenefits(ctx, addonID, func(ctx context.Context, a *entity.Addon) (map[string]any, error) {
		return map[string]any{"removed_benefit_id": benefitID}, uc.deps.AddonBenefits.Delete(ctx, a.ID, benefitID)
	})
}

func (uc *AddonUseCase) changeBenefits(ctx context.Context, id string, fn func(ctx context.Context, a *entity.Addon) (map[string]any, error)) ([]dto.AssignedBenefitResponse, error) {
	err := uc.withAddon(ctx, id, func(ctx context.Context, a *entity.Addon) error {
		meta, err := fn(ctx, a)
		if err != nil {
			return err
		}
		return uc.audit(ctx, auditconstant.ActionAddonBenefitsChanged, a, meta)
	})
	if err != nil {
		return nil, mapAddonDomainError(err)
	}
	items, err := uc.deps.Query.ListAddonBenefits(ctx, id)
	if err != nil {
		return nil, mapAddonDomainError(err)
	}
	return toAssignedBenefitResponses(items), nil
}

// validate memeriksa nilai benefit. Benefit deprecated yang sudah terpasang boleh dipertahankan.
func (uc *AddonUseCase) validate(ctx context.Context, a *entity.Addon, items []dto.BenefitValueInput) ([]entity.AddonBenefit, error) {
	existing, err := uc.deps.AddonBenefits.BenefitIDs(ctx, a.ID)
	if err != nil {
		return nil, err
	}
	assignments := make([]benefitservice.Assignment, 0, len(items))
	for _, b := range items {
		assignments = append(assignments, benefitservice.Assignment{BenefitID: b.BenefitID, Value: b.Value, Existing: existing[b.BenefitID]})
	}
	validated, err := uc.validator.Validate(ctx, a.SolutionID, assignments)
	if err != nil {
		return nil, err
	}
	rows := make([]entity.AddonBenefit, 0, len(validated))
	for _, x := range validated {
		rows = append(rows, entity.AddonBenefit{AddonID: a.ID, BenefitID: x.Benefit.ID, SolutionID: a.SolutionID, Value: x.Value})
	}
	return rows, nil
}

// withAddon menjalankan fn dengan add-on terkunci. Katalog solution dikunci lebih dulu agar perubahan
// plan, add-on, dan benefit yang bersamaan tidak saling melewati pemeriksaan.
func (uc *AddonUseCase) withAddon(ctx context.Context, id string, fn func(ctx context.Context, a *entity.Addon) error) error {
	found, err := uc.deps.Addons.FindByID(ctx, id)
	if err != nil {
		return err
	}
	return uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		if err := uc.deps.Solutions.LockCatalog(ctx, found.SolutionID); err != nil {
			return err
		}
		a, err := uc.deps.Addons.FindByIDForUpdate(ctx, id)
		if err != nil {
			return err
		}
		return fn(ctx, a)
	})
}

func (uc *AddonUseCase) audit(ctx context.Context, action string, a *entity.Addon, meta map[string]any) error {
	if meta == nil {
		meta = map[string]any{}
	}
	meta["code"] = a.Code.Value()
	return uc.deps.Audit.Record(ctx, port.AuditEntry{
		Action: action, SolutionID: &a.SolutionID, TargetType: auditconstant.TargetAddon, TargetID: a.ID, Metadata: meta,
	})
}

// ensureSolutionVisible — solution harus ada; solution inactive disembunyikan dari non-admin.
func (uc *AddonUseCase) ensureSolutionVisible(ctx context.Context, actor *principal.Principal, solutionID string) error {
	sol, err := uc.deps.Solutions.FindByID(ctx, solutionID)
	if err != nil {
		return mapAddonDomainError(err)
	}
	if !sol.IsActive() && !isPlatformAdmin(actor) {
		return mapAddonDomainError(domainerr.New(solutionconstant.CodeSolutionNotFound))
	}
	return nil
}
