package benefit

import (
	"context"
	"strings"
	"time"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	"platform-service/internal/app/principal"
	auditconstant "platform-service/internal/domain/audit/constant"
	"platform-service/internal/domain/benefit/constant"
	"platform-service/internal/domain/benefit/entity"
	benefitrepo "platform-service/internal/domain/benefit/repository"
	benefitservice "platform-service/internal/domain/benefit/service"
	domainerr "platform-service/internal/domain/errors"
	solutionconstant "platform-service/internal/domain/solution/constant"
	solutionrepo "platform-service/internal/domain/solution/repository"
)

type BenefitDeps struct {
	Tx        port.Transactor
	Audit     port.AuditLog
	Repo      benefitrepo.BenefitRepository
	Query     port.BenefitQueryReadModel
	Solutions solutionrepo.SolutionRepository
	// Branches mengaktifkan cabang saat solution mulai membatasi cabang (entitlement.BranchGuard).
	Branches BranchLimiter
}

// BranchLimiter — lihat entitlement.BranchGuard. Dipanggil di dalam transaksi.
type BranchLimiter interface {
	Limited(ctx context.Context, solutionID string) (bool, error)
	FillSolution(ctx context.Context, solutionID string) error
}

type BenefitUseCase struct {
	deps BenefitDeps
	now  func() time.Time
}

func NewBenefitUseCase(deps BenefitDeps) *BenefitUseCase {
	return &BenefitUseCase{deps: deps, now: time.Now}
}

// Create menambah master benefit pada solution.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *BenefitUseCase) Create(ctx context.Context, solutionID string, req dto.CreateBenefitRequest) (*dto.BenefitResponse, error) {
	if _, err := uc.deps.Solutions.FindByID(ctx, solutionID); err != nil {
		return nil, mapBenefitDomainError(err)
	}
	b, err := entity.NewBenefit(entity.NewBenefitParams{
		SolutionID:          solutionID,
		Code:                req.Code,
		Name:                req.Name,
		Description:         req.Description,
		ValueType:           req.ValueType,
		AggregationStrategy: req.AggregationStrategy,
		Unit:                req.Unit,
		Metering:            req.Metering,
		UsageReset:          req.UsageReset,
		UsageSource:         req.UsageSource,
		Enforcement:         req.Enforcement,
		GroupName:           req.GroupName,
		SortOrder:           req.SortOrder,
	}, uc.now())
	if err != nil {
		return nil, mapBenefitDomainError(err)
	}
	err = uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		return uc.limitingBranches(ctx, solutionID, func() error {
			if err := uc.deps.Repo.Save(ctx, b); err != nil {
				return err
			}
			return uc.audit(ctx, auditconstant.ActionBenefitCreated, b)
		})
	})
	if err != nil {
		return nil, mapBenefitDomainError(err)
	}
	resp := toBenefitResponse(b)
	return &resp, nil
}

// List menampilkan benefit milik solution. Solution inactive hanya terlihat oleh platform admin.
//
// Required — auth: user / service (token valid apa pun) | scope: -
func (uc *BenefitUseCase) List(ctx context.Context, actor *principal.Principal, solutionID string, req dto.ListBenefitQuery) ([]dto.BenefitResponse, dto.Meta, error) {
	if err := uc.ensureSolutionVisible(ctx, actor, solutionID); err != nil {
		return nil, dto.Meta{}, err
	}
	items, meta, err := uc.deps.Query.List(ctx, port.BenefitListReadQuery{
		SolutionID: solutionID, ValueType: req.ValueType, Metering: req.Metering, Status: req.Status, Source: req.Source, Search: req.Search,
		PaginationParams: req.PaginationParams,
	})
	if err != nil {
		return nil, dto.Meta{}, mapBenefitDomainError(err)
	}
	return items, meta, nil
}

// Get mengambil detail benefit.
//
// Required — auth: user / service (token valid apa pun) | scope: -
func (uc *BenefitUseCase) Get(ctx context.Context, actor *principal.Principal, benefitID string) (*dto.BenefitResponse, error) {
	b, err := uc.deps.Repo.FindByID(ctx, benefitID)
	if err != nil {
		return nil, mapBenefitDomainError(err)
	}
	if err := uc.ensureSolutionVisible(ctx, actor, b.SolutionID); err != nil {
		// Benefit dari solution yang disembunyikan dilaporkan sebagai benefit tidak ditemukan.
		return nil, mapBenefitDomainError(domainerr.New(constant.CodeBenefitNotFound))
	}
	resp := toBenefitResponse(b)
	return &resp, nil
}

// Update mengubah benefit manual. Men-deprecate benefit yang dipakai plan / add-on aktif ditolak.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *BenefitUseCase) Update(ctx context.Context, benefitID string, req dto.UpdateBenefitRequest) (*dto.BenefitResponse, error) {
	found, err := uc.deps.Repo.FindByID(ctx, benefitID)
	if err != nil {
		return nil, mapBenefitDomainError(err)
	}
	var resp dto.BenefitResponse
	err = uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		if err := uc.deps.Solutions.LockCatalog(ctx, found.SolutionID); err != nil {
			return err
		}
		b, err := uc.deps.Repo.FindByID(ctx, benefitID)
		if err != nil {
			return err
		}
		wasActive := b.IsActive()
		if err := b.Edit(entity.EditBenefitParams{
			Name: req.Name, Description: req.Description, AggregationStrategy: req.AggregationStrategy, Unit: req.Unit,
			UsageReset: req.UsageReset, GroupName: req.GroupName, SortOrder: req.SortOrder, Status: req.Status, Enforcement: req.Enforcement,
		}, uc.now()); err != nil {
			return err
		}
		if wasActive && !b.IsActive() {
			used, err := uc.deps.Repo.UsedByActivePlan(ctx, b.ID)
			if err != nil {
				return err
			}
			if used {
				return domainerr.New(constant.CodeBenefitInUse)
			}
		}
		return uc.limitingBranches(ctx, b.SolutionID, func() error {
			if err := uc.deps.Repo.Save(ctx, b); err != nil {
				return err
			}
			resp = toBenefitResponse(b)
			return uc.audit(ctx, auditconstant.ActionBenefitUpdated, b)
		})
	})
	if err != nil {
		return nil, mapBenefitDomainError(err)
	}
	return &resp, nil
}

// Sync menyelaraskan katalog benefit solution. Idempotent per version; yang hilang menjadi deprecated
// walaupun masih dipakai plan, agar deploy solution tidak tertahan. Nilai per plan tidak ikut sync.
//
// Required — auth: service milik solution atau user platform admin | scope: catalog:sync | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *BenefitUseCase) Sync(ctx context.Context, actor *principal.Principal, solutionID string, req dto.SyncBenefitsRequest) (*dto.SyncBenefitsResponse, error) {
	if !isPlatformAdmin(actor) && (!actor.IsService() || actor.SolutionID != solutionID) {
		return nil, mapBenefitDomainError(domainerr.New(constant.CodeBenefitSyncForbidden))
	}
	version := strings.TrimSpace(req.Version)
	if version == "" || len(version) > constant.VersionMaxLength {
		return nil, mapBenefitDomainError(domainerr.New(constant.CodeBenefitVersionInvalid))
	}
	now := uc.now()
	catalog := make([]*entity.Benefit, 0, len(req.Benefits))
	for i, d := range req.Benefits {
		b, err := entity.NewBenefit(entity.NewBenefitParams{
			SolutionID: solutionID, Code: d.Code, Name: d.Name, Description: d.Description, ValueType: d.ValueType,
			AggregationStrategy: d.AggregationStrategy, Unit: d.Unit, Metering: d.Metering, UsageReset: d.UsageReset,
			UsageSource: d.UsageSource, Enforcement: d.Enforcement, GroupName: d.Group, SortOrder: i,
		}, now)
		if err != nil {
			return nil, mapBenefitDomainError(err)
		}
		catalog = append(catalog, b)
	}

	resp := &dto.SyncBenefitsResponse{Version: version}
	err := uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		sol, err := uc.deps.Solutions.FindByIDForUpdate(ctx, solutionID)
		if err != nil {
			return err
		}
		if sol.HasBenefitCatalogVersion(version) {
			return nil
		}
		existing, err := uc.deps.Repo.ListBySolution(ctx, solutionID)
		if err != nil {
			return err
		}
		plan, err := benefitservice.PlanCatalogSync(existing, catalog, now)
		if err != nil {
			return err
		}
		if err := uc.limitingBranches(ctx, solutionID, func() error {
			for _, b := range plan.Changed {
				if err := uc.deps.Repo.Save(ctx, b); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
		sol.SetBenefitCatalogVersion(version, now)
		if err := uc.deps.Solutions.Save(ctx, sol); err != nil {
			return err
		}
		resp.Changed = true
		resp.SyncCounts = dto.SyncCounts{
			Created: plan.Created, Updated: plan.Updated, Reactivated: plan.Reactivated, Deprecated: plan.Deprecated, Unchanged: plan.Unchanged,
		}
		return uc.deps.Audit.Record(ctx, port.AuditEntry{
			Action: auditconstant.ActionBenefitCatalogSynced, SolutionID: &solutionID,
			TargetType: auditconstant.TargetSolution, TargetID: solutionID,
			Metadata: map[string]any{"version": version, "created": plan.Created, "updated": plan.Updated, "reactivated": plan.Reactivated, "deprecated": plan.Deprecated},
		})
	})
	if err != nil {
		return nil, mapBenefitDomainError(err)
	}
	return resp, nil
}

// limitingBranches menjalankan change; bila karenanya solution mulai membatasi cabang (benefit platform.branches
// hard pertama), company yang berlangganan mendapat cabang aktif sampai batasnya.
func (uc *BenefitUseCase) limitingBranches(ctx context.Context, solutionID string, change func() error) error {
	before, err := uc.deps.Branches.Limited(ctx, solutionID)
	if err != nil {
		return err
	}
	if err := change(); err != nil {
		return err
	}
	after, err := uc.deps.Branches.Limited(ctx, solutionID)
	if err != nil || before || !after {
		return err
	}
	return uc.deps.Branches.FillSolution(ctx, solutionID)
}

func (uc *BenefitUseCase) audit(ctx context.Context, action string, b *entity.Benefit) error {
	return uc.deps.Audit.Record(ctx, port.AuditEntry{
		Action: action, SolutionID: &b.SolutionID, TargetType: auditconstant.TargetBenefit, TargetID: b.ID,
		Metadata: map[string]any{
			"code": b.Code.Value(), "name": b.Name, "aggregation_strategy": string(b.AggregationStrategy),
			"usage_reset": string(b.UsageReset), "status": string(b.Status), "enforcement": string(b.Enforcement),
		},
	})
}

// ensureSolutionVisible — solution harus ada; solution inactive disembunyikan dari non-admin.
func (uc *BenefitUseCase) ensureSolutionVisible(ctx context.Context, actor *principal.Principal, solutionID string) error {
	sol, err := uc.deps.Solutions.FindByID(ctx, solutionID)
	if err != nil {
		return mapBenefitDomainError(err)
	}
	if !sol.IsActive() && !isPlatformAdmin(actor) {
		return mapBenefitDomainError(domainerr.New(solutionconstant.CodeSolutionNotFound))
	}
	return nil
}
