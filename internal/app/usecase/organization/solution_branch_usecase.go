package organization

import (
	"context"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	"platform-service/internal/app/principal"
	authzconstant "platform-service/internal/domain/authz/constant"
	authzservice "platform-service/internal/domain/authz/service"
	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/organization/constant"
	"platform-service/internal/domain/organization/entity"
	"platform-service/internal/domain/organization/service"
	"platform-service/internal/domain/organization/valueobject"
	solutionconstant "platform-service/internal/domain/solution/constant"
)

// SolutionBranchManager mengelola cabang aktif solution ber-batas cabang (entitlement.BranchGuard).
// Semua method dipanggil di dalam transaksi.
type SolutionBranchManager interface {
	Limited(ctx context.Context, solutionID string) (bool, error)
	Activate(ctx context.Context, companyID, solutionID, branchID string, by *string) error
	Deactivate(ctx context.Context, companyID, solutionID, branchID string) error
	BranchCreated(ctx context.Context, companyID, branchID string) error
	BranchDeleted(ctx context.Context, branchID string) error
}

// SolutionBranchUseCase — cabang company yang aktif di satu solution (plan PB). Solution yang membatasi
// cabang (benefit platform.branches ber-enforcement hard, access_mode subscription) hanya boleh memakai
// cabang aktif; solution lain memakai seluruh cabang.
type SolutionBranchUseCase struct {
	deps   OrganizationDeps
	access *service.AccessPolicy
}

func NewSolutionBranchUseCase(deps OrganizationDeps) *SolutionBranchUseCase {
	return &SolutionBranchUseCase{deps: deps, access: service.NewAccessPolicy(deps.Members, deps.Companies, deps.Gate)}
}

// List menampilkan cabang company beserta keadaannya di solution.
//
// Required — auth: user (platform admin, atau member active dengan cid = companyId) atau service milik solution | scope: org:read
func (uc *SolutionBranchUseCase) List(ctx context.Context, actor *principal.Principal, companyID, solutionID string, req dto.ListSolutionBranchQuery) ([]dto.SolutionBranchResponse, dto.Meta, error) {
	if err := uc.authorize(ctx, actor, companyID, solutionID); err != nil {
		return nil, dto.Meta{}, err
	}
	limited, err := uc.deps.SolutionBranches.Limited(ctx, solutionID)
	if err != nil {
		return nil, dto.Meta{}, mapCompanyDomainError(err)
	}
	items, meta, err := uc.deps.BranchQuery.ListSolutionBranches(ctx, port.SolutionBranchListReadQuery{
		CompanyID: companyID, SolutionID: solutionID, Limited: limited, Active: req.Active, Status: req.Status, Search: req.Search,
		PaginationParams: req.PaginationParams,
	})
	if err != nil {
		return nil, dto.Meta{}, mapCompanyDomainError(err)
	}
	return items, meta, nil
}

// Activate mengaktifkan cabang di solution. Melewati batas paket → 409 BRANCH_LIMIT_REACHED; solution
// yang tidak membatasi cabang → 409. Sudah aktif → tanpa perubahan.
//
// Required — auth: user (platform admin, atau member dengan permission branch.manage di cabang / company-nya) atau service milik solution | scope: org:write
func (uc *SolutionBranchUseCase) Activate(ctx context.Context, actor *principal.Principal, companyID, solutionID, branchID string) error {
	b, err := uc.manageableBranch(ctx, actor, companyID, solutionID, branchID)
	if err != nil {
		return err
	}
	if b.Status != valueobject.OrgStatusActive {
		return mapCompanyDomainError(domainerr.New(constant.CodeBranchInactive))
	}
	var by *string
	if actor.IsUser() {
		by = &actor.UserID
	}
	err = uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		return uc.deps.SolutionBranches.Activate(ctx, companyID, solutionID, branchID, by)
	})
	if err != nil {
		return mapCompanyDomainError(err)
	}
	return nil
}

// Deactivate menonaktifkan cabang di solution. Belum aktif → tanpa perubahan.
//
// Required — auth: user (platform admin, atau member dengan permission branch.manage di cabang / company-nya) atau service milik solution | scope: org:write
func (uc *SolutionBranchUseCase) Deactivate(ctx context.Context, actor *principal.Principal, companyID, solutionID, branchID string) error {
	if _, err := uc.manageableBranch(ctx, actor, companyID, solutionID, branchID); err != nil {
		return err
	}
	err := uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		return uc.deps.SolutionBranches.Deactivate(ctx, companyID, solutionID, branchID)
	})
	if err != nil {
		return mapCompanyDomainError(err)
	}
	return nil
}

// authorize: token service hanya untuk solution miliknya; company & solution harus ada; akses company
// mengikuti AccessPolicy (baca tanpa gate langganan, sama dengan entitlement).
func (uc *SolutionBranchUseCase) authorize(ctx context.Context, actor *principal.Principal, companyID, solutionID string) error {
	if actor.IsService() && actor.SolutionID != solutionID {
		return mapCompanyDomainError(domainerr.New(constant.CodeCompanyAccessDenied))
	}
	if err := uc.access.EnsureCanAccess(ctx, accessorOf(actor).WithoutGate(), companyID); err != nil {
		return mapCompanyDomainError(err)
	}
	if _, err := uc.deps.Companies.FindByID(ctx, companyID); err != nil {
		return mapCompanyDomainError(err)
	}
	sol, err := uc.deps.Solutions.FindByID(ctx, solutionID)
	if err != nil {
		return mapCompanyDomainError(err)
	}
	if !sol.IsActive() && !(actor.IsUser() && actor.IsPlatformAdmin) {
		return mapCompanyDomainError(domainerr.New(solutionconstant.CodeSolutionNotFound))
	}
	return nil
}

// manageableBranch — authorize + cabang milik company (belum dihapus) + permission branch.manage pada cabang.
func (uc *SolutionBranchUseCase) manageableBranch(ctx context.Context, actor *principal.Principal, companyID, solutionID, branchID string) (*entity.Branch, error) {
	if err := uc.authorize(ctx, actor, companyID, solutionID); err != nil {
		return nil, err
	}
	b, err := uc.deps.Branches.FindByID(ctx, branchID)
	if err != nil {
		return nil, mapCompanyDomainError(err)
	}
	if b.CompanyID != companyID {
		return nil, mapCompanyDomainError(domainerr.New(constant.CodeBranchNotFound))
	}
	if err := ensurePermission(ctx, uc.deps.Admin, actor, companyID, authzconstant.PermBranchManage, authzservice.BranchScope(companyID, b.ID)); err != nil {
		return nil, err
	}
	return b, nil
}
