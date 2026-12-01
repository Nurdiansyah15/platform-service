package plan

import (
	"context"
	"encoding/json"
	"time"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	"platform-service/internal/app/principal"
	auditconstant "platform-service/internal/domain/audit/constant"
	benefitrepo "platform-service/internal/domain/benefit/repository"
	benefitservice "platform-service/internal/domain/benefit/service"
	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/plan/constant"
	"platform-service/internal/domain/plan/entity"
	planrepo "platform-service/internal/domain/plan/repository"
	solutionconstant "platform-service/internal/domain/solution/constant"
	solutionrepo "platform-service/internal/domain/solution/repository"
)

type PlanDeps struct {
	Audit        port.AuditLog
	Tx           port.Transactor
	Plans        planrepo.PlanRepository
	PlanBenefits planrepo.PlanBenefitRepository
	Benefits     benefitrepo.BenefitRepository
	Solutions    solutionrepo.SolutionRepository
	Query        port.PlanQueryReadModel
}

type PlanUseCase struct {
	deps      PlanDeps
	validator *benefitservice.AssignmentValidator
	now       func() time.Time
}

func NewPlanUseCase(deps PlanDeps) *PlanUseCase {
	return &PlanUseCase{deps: deps, validator: benefitservice.NewAssignmentValidator(deps.Benefits), now: time.Now}
}

// Create menambah plan pada solution.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *PlanUseCase) Create(ctx context.Context, solutionID string, req dto.CreatePlanRequest) (*dto.PlanResponse, error) {
	if _, err := uc.deps.Solutions.FindByID(ctx, solutionID); err != nil {
		return nil, mapPlanDomainError(err)
	}
	cycles, err := cycleParams(req.Cycles)
	if err != nil {
		return nil, mapPlanDomainError(err)
	}
	p, err := entity.NewPlan(entity.NewPlanParams{
		SolutionID: solutionID, Code: req.Code, Name: req.Name, Description: req.Description, Currency: req.Currency,
		Cycles: cycles, PriceModel: req.PriceModel, UnitBenefitID: req.UnitBenefitID, TrialDays: req.TrialDays,
		IsActive: req.IsActive, IsPublic: req.IsPublic, SelfService: req.SelfService, IsDefault: req.IsDefault,
		IsFeatured: req.IsFeatured, SortOrder: req.SortOrder,
	}, uc.now())
	if err != nil {
		return nil, mapPlanDomainError(err)
	}
	err = uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		if err := uc.deps.Solutions.LockCatalog(ctx, solutionID); err != nil {
			return err
		}
		if err := uc.save(ctx, p, true); err != nil {
			return err
		}
		return uc.audit(ctx, auditconstant.ActionPlanCreated, p, auditDetail(p))
	})
	if err != nil {
		return nil, mapPlanDomainError(err)
	}
	resp := toPlanResponse(p, true)
	return &resp, nil
}

// List menampilkan plan solution. Non-admin hanya melihat plan aktif dari solution aktif; plan tidak
// publik hanya terlihat oleh platform admin dan token service solution pemiliknya.
//
// Required — auth: user / service (token valid apa pun) | scope: -
func (uc *PlanUseCase) List(ctx context.Context, actor *principal.Principal, solutionID string, req dto.ListPlanQuery) ([]dto.PlanResponse, dto.Meta, error) {
	if err := uc.ensureSolutionVisible(ctx, actor, solutionID); err != nil {
		return nil, dto.Meta{}, err
	}
	isActive := req.IsActive
	if !isPlatformAdmin(actor) {
		active := true
		isActive = &active
	}
	items, meta, err := uc.deps.Query.ListPlans(ctx, port.PlanListReadQuery{
		SolutionID: solutionID, IsActive: isActive, PublicOnly: !seesPrivate(actor, solutionID),
		ActiveCyclesOnly: !isPlatformAdmin(actor), Search: req.Search, PaginationParams: req.PaginationParams,
	})
	if err != nil {
		return nil, dto.Meta{}, mapPlanDomainError(err)
	}
	return items, meta, nil
}

// Get mengambil detail plan. Yang tidak boleh dilihat dilaporkan tidak ditemukan.
//
// Required — auth: user / service (token valid apa pun) | scope: -
func (uc *PlanUseCase) Get(ctx context.Context, actor *principal.Principal, planID string) (*dto.PlanResponse, error) {
	p, err := uc.visible(ctx, actor, planID)
	if err != nil {
		return nil, err
	}
	resp := toPlanResponse(p, isPlatformAdmin(actor))
	return &resp, nil
}

// Update mengubah plan. Subscription berjalan tidak terpengaruh.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *PlanUseCase) Update(ctx context.Context, planID string, req dto.UpdatePlanRequest) (*dto.PlanResponse, error) {
	cycles, err := cycleParams(req.Cycles)
	if err != nil {
		return nil, mapPlanDomainError(err)
	}
	var resp dto.PlanResponse
	err = uc.withPlan(ctx, planID, func(ctx context.Context, p *entity.Plan) error {
		previousUnit := p.UnitBenefitID
		if err := p.Edit(entity.EditPlanParams{
			Name: req.Name, Description: req.Description, Currency: req.Currency, Cycles: cycles, PriceModel: req.PriceModel,
			UnitBenefitID: req.UnitBenefitID, TrialDays: req.TrialDays, IsActive: req.IsActive, IsPublic: req.IsPublic,
			SelfService: req.SelfService, IsDefault: req.IsDefault, IsFeatured: req.IsFeatured, SortOrder: req.SortOrder,
		}, uc.now()); err != nil {
			return err
		}
		unitChanged := p.UnitBenefitID != nil && (previousUnit == nil || *previousUnit != *p.UnitBenefitID)
		if err := uc.save(ctx, p, unitChanged); err != nil {
			return err
		}
		resp = toPlanResponse(p, true)
		return uc.audit(ctx, auditconstant.ActionPlanUpdated, p, auditDetail(p))
	})
	if err != nil {
		return nil, mapPlanDomainError(err)
	}
	return &resp, nil
}

// Archive mengarsipkan plan. Ditolak bila masih dipakai subscription live atau menjadi plan default.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *PlanUseCase) Archive(ctx context.Context, planID string) error {
	err := uc.withPlan(ctx, planID, func(ctx context.Context, p *entity.Plan) error {
		used, err := uc.deps.Plans.HasLiveSubscription(ctx, p.ID)
		if err != nil {
			return err
		}
		if used {
			return domainerr.New(constant.CodePlanInUse)
		}
		if err := p.Archive(uc.now()); err != nil {
			return err
		}
		if err := uc.deps.Plans.Save(ctx, p); err != nil {
			return err
		}
		return uc.audit(ctx, auditconstant.ActionPlanArchived, p, nil)
	})
	if err != nil {
		return mapPlanDomainError(err)
	}
	return nil
}

// save menyimpan plan; tanda default dipindah dari plan lain, benefit unit harus angka, aktif, dan
// milik solution yang sama.
func (uc *PlanUseCase) save(ctx context.Context, p *entity.Plan, checkUnit bool) error {
	if checkUnit && p.UnitBenefitID != nil {
		found, err := uc.deps.Benefits.FindByIDs(ctx, []string{*p.UnitBenefitID})
		if err != nil {
			return err
		}
		if len(found) == 0 || found[0].SolutionID != p.SolutionID || !found[0].ValueType.IsNumeric() || !found[0].IsActive() {
			return domainerr.New(constant.CodePlanUnitBenefitInvalid)
		}
	}
	if p.IsDefault {
		if err := uc.deps.Plans.ClearDefault(ctx, p.SolutionID, p.ID); err != nil {
			return err
		}
	}
	return uc.deps.Plans.Save(ctx, p)
}

// visible memuat plan yang boleh dilihat actor (lihat List).
func (uc *PlanUseCase) visible(ctx context.Context, actor *principal.Principal, planID string) (*entity.Plan, error) {
	p, err := uc.deps.Plans.FindByID(ctx, planID)
	if err != nil {
		return nil, mapPlanDomainError(err)
	}
	if isPlatformAdmin(actor) {
		return p, nil
	}
	if !p.IsActive || (!p.IsPublic && !seesPrivate(actor, p.SolutionID)) || uc.ensureSolutionVisible(ctx, actor, p.SolutionID) != nil {
		return nil, mapPlanDomainError(domainerr.New(constant.CodePlanNotFound))
	}
	return p, nil
}

// ListBenefits menampilkan nilai benefit pada plan.
//
// Required — auth: user / service (token valid apa pun) | scope: -
func (uc *PlanUseCase) ListBenefits(ctx context.Context, actor *principal.Principal, planID string) ([]dto.AssignedBenefitResponse, error) {
	p, err := uc.visible(ctx, actor, planID)
	if err != nil {
		return nil, err
	}
	items, err := uc.deps.Query.ListPlanBenefits(ctx, p.ID)
	if err != nil {
		return nil, mapPlanDomainError(err)
	}
	return toAssignedBenefitResponses(items), nil
}

// ReplaceBenefits mengganti seluruh benefit plan (replace-all, idempotent). Tidak
// memengaruhi subscription berjalan karena entitlement dihitung dari snapshot.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *PlanUseCase) ReplaceBenefits(ctx context.Context, planID string, req dto.ReplaceBenefitsRequest) ([]dto.AssignedBenefitResponse, error) {
	return uc.changeBenefits(ctx, planID, func(ctx context.Context, p *entity.Plan) (map[string]any, error) {
		rows, err := uc.validate(ctx, p, req.Benefits)
		if err != nil {
			return nil, err
		}
		values := make(map[string]json.RawMessage, len(rows))
		for _, r := range rows {
			values[r.BenefitID] = r.Value
		}
		return map[string]any{"replaced": values}, uc.deps.PlanBenefits.ReplaceAll(ctx, p.ID, rows)
	})
}

// SetBenefit memasang atau mengganti nilai satu benefit.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *PlanUseCase) SetBenefit(ctx context.Context, planID, benefitID string, req dto.SetBenefitValueRequest) ([]dto.AssignedBenefitResponse, error) {
	return uc.changeBenefits(ctx, planID, func(ctx context.Context, p *entity.Plan) (map[string]any, error) {
		rows, err := uc.validate(ctx, p, []dto.BenefitValueInput{{BenefitID: benefitID, Value: req.Value}})
		if err != nil {
			return nil, err
		}
		return map[string]any{"benefit_id": benefitID, "value": rows[0].Value}, uc.deps.PlanBenefits.Set(ctx, rows[0])
	})
}

// RemoveBenefit melepas satu benefit.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *PlanUseCase) RemoveBenefit(ctx context.Context, planID, benefitID string) ([]dto.AssignedBenefitResponse, error) {
	return uc.changeBenefits(ctx, planID, func(ctx context.Context, p *entity.Plan) (map[string]any, error) {
		return map[string]any{"removed_benefit_id": benefitID}, uc.deps.PlanBenefits.Delete(ctx, p.ID, benefitID)
	})
}

func (uc *PlanUseCase) changeBenefits(ctx context.Context, id string, fn func(ctx context.Context, p *entity.Plan) (map[string]any, error)) ([]dto.AssignedBenefitResponse, error) {
	err := uc.withPlan(ctx, id, func(ctx context.Context, p *entity.Plan) error {
		meta, err := fn(ctx, p)
		if err != nil {
			return err
		}
		return uc.audit(ctx, auditconstant.ActionPlanBenefitsChanged, p, meta)
	})
	if err != nil {
		return nil, mapPlanDomainError(err)
	}
	items, err := uc.deps.Query.ListPlanBenefits(ctx, id)
	if err != nil {
		return nil, mapPlanDomainError(err)
	}
	return toAssignedBenefitResponses(items), nil
}

// validate memeriksa nilai benefit. Benefit deprecated yang sudah terpasang boleh dipertahankan.
func (uc *PlanUseCase) validate(ctx context.Context, p *entity.Plan, items []dto.BenefitValueInput) ([]entity.PlanBenefit, error) {
	existing, err := uc.deps.PlanBenefits.BenefitIDs(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	assignments := make([]benefitservice.Assignment, 0, len(items))
	for _, b := range items {
		assignments = append(assignments, benefitservice.Assignment{BenefitID: b.BenefitID, Value: b.Value, Existing: existing[b.BenefitID]})
	}
	validated, err := uc.validator.Validate(ctx, p.SolutionID, assignments)
	if err != nil {
		return nil, err
	}
	rows := make([]entity.PlanBenefit, 0, len(validated))
	for _, x := range validated {
		rows = append(rows, entity.PlanBenefit{PlanID: p.ID, BenefitID: x.Benefit.ID, SolutionID: p.SolutionID, Value: x.Value})
	}
	return rows, nil
}

// withPlan menjalankan fn dengan plan terkunci. Katalog solution dikunci lebih dulu agar perubahan
// plan, add-on, dan benefit yang bersamaan tidak saling melewati pemeriksaan.
func (uc *PlanUseCase) withPlan(ctx context.Context, id string, fn func(ctx context.Context, p *entity.Plan) error) error {
	found, err := uc.deps.Plans.FindByID(ctx, id)
	if err != nil {
		return err
	}
	return uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		if err := uc.deps.Solutions.LockCatalog(ctx, found.SolutionID); err != nil {
			return err
		}
		p, err := uc.deps.Plans.FindByIDForUpdate(ctx, id)
		if err != nil {
			return err
		}
		return fn(ctx, p)
	})
}

func (uc *PlanUseCase) audit(ctx context.Context, action string, p *entity.Plan, meta map[string]any) error {
	if meta == nil {
		meta = map[string]any{}
	}
	meta["code"] = p.Code.Value()
	return uc.deps.Audit.Record(ctx, port.AuditEntry{
		Action: action, SolutionID: &p.SolutionID, TargetType: auditconstant.TargetPlan, TargetID: p.ID, Metadata: meta,
	})
}

// ensureSolutionVisible — solution harus ada; solution inactive disembunyikan dari non-admin.
func (uc *PlanUseCase) ensureSolutionVisible(ctx context.Context, actor *principal.Principal, solutionID string) error {
	sol, err := uc.deps.Solutions.FindByID(ctx, solutionID)
	if err != nil {
		return mapPlanDomainError(err)
	}
	if !sol.IsActive() && !isPlatformAdmin(actor) {
		return mapPlanDomainError(domainerr.New(solutionconstant.CodeSolutionNotFound))
	}
	return nil
}
