// Package solutionimport berisi usecase impor company dari solution standalone ke platform
// (docs/domain/solution-import.md, docs/plan/solution-import.md).
package solutionimport

import (
	"context"
	"errors"
	"time"

	"platform-service/internal/app/apperror"
	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	"platform-service/internal/app/principal"
	"platform-service/internal/app/usecase/authz"
	"platform-service/internal/app/usecase/subscription"
	authzservice "platform-service/internal/domain/authz/service"
	domainerr "platform-service/internal/domain/errors"
	orgentity "platform-service/internal/domain/organization/entity"
	orgrepo "platform-service/internal/domain/organization/repository"
	orgservice "platform-service/internal/domain/organization/service"
	permrepo "platform-service/internal/domain/permission/repository"
	planrepo "platform-service/internal/domain/plan/repository"
	roleentity "platform-service/internal/domain/role/entity"
	rolerepo "platform-service/internal/domain/role/repository"
	solutionconstant "platform-service/internal/domain/solution/constant"
	solutionentity "platform-service/internal/domain/solution/entity"
	solutionrepo "platform-service/internal/domain/solution/repository"
	clientconstant "platform-service/internal/domain/solutionclient/constant"
	clientrepo "platform-service/internal/domain/solutionclient/repository"
	"platform-service/internal/domain/solutionimport/constant"
	"platform-service/internal/domain/solutionimport/entity"
	importrepo "platform-service/internal/domain/solutionimport/repository"
	"platform-service/internal/domain/solutionimport/schema"
	"platform-service/internal/domain/solutionimport/service"
	vo "platform-service/internal/domain/solutionimport/valueobject"
	subentity "platform-service/internal/domain/subscription/entity"
	userentity "platform-service/internal/domain/user/entity"
	userrepo "platform-service/internal/domain/user/repository"
	userservice "platform-service/internal/domain/user/service"
)

// OrgWriter — organization.ImportWriter.
type OrgWriter interface {
	CreateCompany(ctx context.Context, c *orgentity.Company) error
	CreateBranch(ctx context.Context, b *orgentity.Branch) error
	CreateAccountMember(ctx context.Context, u *userentity.User, m *orgentity.CompanyMember) error
	AddMember(ctx context.Context, m *orgentity.CompanyMember) error
	LockCompany(ctx context.Context, id string) (*orgentity.Company, error)
	UpdateCompany(ctx context.Context, c *orgentity.Company) error
	FindBranch(ctx context.Context, id string) (*orgentity.Branch, error)
	UpdateBranch(ctx context.Context, b *orgentity.Branch) error
	MemberForUpdate(ctx context.Context, companyID, userID string) (*orgentity.CompanyMember, error)
	SaveMemberStatus(ctx context.Context, m *orgentity.CompanyMember, now time.Time) error
	BranchesByCode(ctx context.Context, companyID string, codes []string) (map[string]*orgentity.Branch, error)
	CloseCompany(ctx context.Context, c *orgentity.Company, now time.Time) (bool, error)
	DeleteBranch(ctx context.Context, id string, now time.Time) (bool, error)
	HasOtherMembership(ctx context.Context, userID, companyID string) (bool, error)
}

// RoleCreator — role.RoleUseCase.
type RoleCreator interface {
	CreateCompanyRoleForImport(ctx context.Context, p roleentity.NewRoleParams, perms []roleentity.PermissionInput) (*roleentity.Role, error)
	LoadCompanyRoleForImport(ctx context.Context, roleID string) (*roleentity.Role, map[string]string, error)
	UpdateCompanyRoleForImport(ctx context.Context, r *roleentity.Role, name, description *string, perms []roleentity.PermissionInput) error
	DeleteCompanyRoleForImport(ctx context.Context, roleID string) (bool, error)
}

// RoleAssigner — authz.AuthzUseCase.
type RoleAssigner interface {
	AssignForImport(ctx context.Context, st *authz.ImportAssignState, actor *principal.Principal, companyID, userID, roleID string, values, labels map[string]string) (string, bool, error)
	RevokeForImport(ctx context.Context, actor *principal.Principal, companyID, assignmentID string) (bool, error)
}

// CompanyAdminGranter — authz.CompanyAdminGranter.
type CompanyAdminGranter interface {
	LockCompanyAdminRole(ctx context.Context) (bool, error)
	GrantCompanyAdmin(ctx context.Context, companyID, userID string, now time.Time) error
	EnsureNotLast(ctx context.Context, companyID, userID string) error
}

// SubscriptionCreator — subscription.SubscriptionUseCase.
type SubscriptionCreator interface {
	CreateForImport(ctx context.Context, p subscription.ImportSubscriptionParams, now time.Time) (*subentity.Subscription, error)
	CancelForImport(ctx context.Context, companyID, solutionID string, now time.Time) (bool, error)
}

// AccountStatus — user.UserUseCase: menonaktifkan akun hasil impor (revert) dan mengaktifkannya kembali
// (impor ulang sesudah revert).
type AccountStatus interface {
	DeactivateForImport(ctx context.Context, userID string) (bool, error)
	ReactivateForImport(ctx context.Context, userID string) (bool, error)
}

// SolutionBranches — entitlement.BranchGuard.
type SolutionBranches interface {
	Limited(ctx context.Context, solutionID string) (bool, error)
	Activate(ctx context.Context, companyID, solutionID, branchID string, by *string) error
}

type ImportDeps struct {
	Tx      port.Transactor
	Outbox  port.EventOutbox
	Audit   port.AuditLog
	Imports importrepo.ImportRepository
	Refs    importrepo.ExternalRefRepository
	Query   port.ImportQueryReadModel
	// CallingCode — kode negara untuk normalisasi telepon (sama dengan login).
	CallingCode string
	Solutions   solutionrepo.SolutionRepository
	Clients     clientrepo.SolutionClientRepository
	Console     authzservice.ConsoleSolution
	Companies   orgrepo.CompanyRepository
	// Access — AccessPolicy untuk company tujuan mode merge.
	Access      *orgservice.AccessPolicy
	Users       userrepo.UserRepository
	Plans       planrepo.PlanRepository
	Roles       rolerepo.RoleRepository
	Permissions permrepo.PermissionRepository
	ScopeTypes  permrepo.ScopeTypeRepository

	Org              OrgWriter
	RoleWriter       RoleCreator
	Assigner         RoleAssigner
	CompanyAdmin     CompanyAdminGranter
	Subscriptions    SubscriptionCreator
	SolutionBranches SolutionBranches
	Accounts         AccountStatus
	// InvitationTTL — umur undangan member invited (sama dengan jalur member biasa).
	InvitationTTL time.Duration
}

type ImportUseCase struct {
	deps        ImportDeps
	validator   service.BundleValidator
	identifiers userservice.Identifiers
	now         func() time.Time
}

func NewImportUseCase(deps ImportDeps) *ImportUseCase {
	return &ImportUseCase{
		deps:        deps,
		validator:   service.NewBundleValidator(deps.CallingCode),
		identifiers: userservice.NewIdentifiers(deps.CallingCode),
		now:         time.Now,
	}
}

// errDryRunRollback — sentinel agar transaksi dry run selalu di-rollback.
var errDryRunRollback = errors.New("solutionimport: dry run rollback")

// Apply memvalidasi bundle lalu menerapkannya dalam satu transaksi. created = true untuk impor pertama
// (201). Bundle identik dengan run terakhir = replay: tidak ada yang ditulis, respons berisi hasil
// tersimpan (200). expectFingerprint (opsional, dari dry run) membatalkan apply bila rencana yang dihitung
// ulang di dalam transaksi berbeda (409 IMPORT_PLAN_CHANGED beserta rencana baru, R16).
//
// Required — auth: user (platform admin) atau service milik solution | scope: org:import
func (uc *ImportUseCase) Apply(ctx context.Context, actor *principal.Principal, solutionID string, raw []byte, expectFingerprint string) (*dto.ImportResponse, bool, error) {
	sol, err := uc.authorize(ctx, actor, solutionID)
	if err != nil {
		return nil, false, err
	}
	b, err := uc.parse(actor, raw)
	if err != nil {
		return nil, false, err
	}
	who, err := uc.actorOf(ctx, actor)
	if err != nil {
		return nil, false, mapImportError(err)
	}

	var (
		resp    *dto.ImportResponse
		created bool
	)
	err = uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		if resp, created, err = uc.applyTx(ctx, actor, who, sol, b); err != nil {
			return err
		}
		if expectFingerprint != "" && resp.Plan != nil && resp.PlanFingerprint != expectFingerprint {
			return apperror.New(apperror.CodeImportPlanChanged, string(constant.CodeImportPlanChanged),
				dto.ImportPlanChanged{PlanFingerprint: resp.PlanFingerprint, Plan: resp.Plan})
		}
		return nil
	})
	if err != nil {
		return nil, false, mapImportError(err)
	}
	return resp, created, nil
}

// DryRun menjalankan kode Apply yang sama di transaksi yang selalu di-rollback, lalu mengembalikan
// rencana dan plan_fingerprint. Galat bundle (validasi, keadaan platform, impor completed / basi) tidak
// menjadi galat HTTP: respons valid = false beserta errors / error_code. Tidak ada yang tersimpan,
// termasuk run, event, dan audit.
//
// Required — auth: user (platform admin) atau service milik solution | scope: org:import
func (uc *ImportUseCase) DryRun(ctx context.Context, actor *principal.Principal, solutionID string, raw []byte) (*dto.ImportResponse, error) {
	sol, err := uc.authorize(ctx, actor, solutionID)
	if err != nil {
		return nil, err
	}
	b, err := uc.parse(actor, raw)
	if err != nil {
		return dryRunInvalid(err, nil)
	}
	who, err := uc.actorOf(ctx, actor)
	if err != nil {
		return nil, mapImportError(err)
	}

	var (
		resp    *dto.ImportResponse
		created bool
	)
	err = uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		if resp, created, err = uc.applyTx(ctx, actor, who, sol, b); err != nil {
			return err
		}
		return errDryRunRollback
	})
	if !errors.Is(err, errDryRunRollback) {
		return dryRunInvalid(mapImportError(err), &b)
	}
	dryRunView(resp, created)
	return resp, nil
}

// applyTx — isi transaksi impor (dipakai Apply dan DryRun): kunci impor, lalu run pertama, replay, atau
// jalan ulang.
func (uc *ImportUseCase) applyTx(ctx context.Context, actor *principal.Principal, who entity.Actor, sol *solutionentity.Solution,
	b vo.Bundle) (*dto.ImportResponse, bool, error) {
	if err := uc.deps.Imports.Lock(ctx, sol.ID, b.Source.Instance, b.Company.Ref); err != nil {
		return nil, false, err
	}
	existing, err := uc.deps.Imports.FindLiveByKey(ctx, sol.ID, b.Source.Instance, b.Company.Ref)
	switch {
	case err == nil:
		resp, err := uc.rerun(ctx, actor, who, sol, existing, b)
		return resp, false, err
	case !isDomainCode(err, constant.CodeImportNotFound):
		return nil, false, err
	}
	resp, err := newApplier(uc, actor, who, sol, b, nil).run(ctx)
	if err != nil {
		return nil, false, err
	}
	return resp, true, nil
}

// dryRunInvalid — galat yang dilaporkan dry run sebagai valid = false (200); galat transport (hak akses,
// solution, kunci impor, internal) tetap galat.
func dryRunInvalid(err error, b *vo.Bundle) (*dto.ImportResponse, error) {
	var ae *apperror.AppError
	if !errors.As(err, &ae) {
		return nil, err
	}
	resp := &dto.ImportResponse{DryRun: true, Valid: false}
	switch ae.Code {
	case apperror.CodeImportInvalid:
		resp.ErrorCode = string(ae.Code)
		resp.Errors, _ = ae.Details.([]dto.ImportFieldError)
	case apperror.CodeImportAlreadyCompleted, apperror.CodeImportStale:
		resp.ErrorCode = string(ae.Code)
	case apperror.CodeConflict:
		resp.ErrorCode = ae.Message // DOMAIN_SOLUTION_IMPORT_REF_CONFLICT / COMPANY_TAKEN
	default:
		return nil, err
	}
	if b != nil {
		resp.Mode, resp.SourceSystem, resp.SourceInstance = string(b.Mode), b.Source.System, b.Source.Instance
		resp.CompanyRef, resp.BundleHash, resp.ExportedAt = b.Company.Ref, b.Hash(), b.Source.ExportedAt
	}
	return resp, nil
}

// rerun — kunci impor sudah punya impor live. Bundle identik dengan run terakhir = replay (tanpa tulis,
// tanpa event, ID2); selain itu bundle disamakan per ref (ID3) selama impor applied dan exported_at tidak
// mundur (R8).
func (uc *ImportUseCase) rerun(ctx context.Context, actor *principal.Principal, who entity.Actor, sol *solutionentity.Solution,
	i *entity.Import, b vo.Bundle) (*dto.ImportResponse, error) {
	if i.IsReplay(b.Hash()) {
		resp, err := uc.response(ctx, i)
		if err != nil {
			return nil, err
		}
		resp.Replay = true
		return resp, nil
	}
	if err := i.EnsureCanRun(b.Source.ExportedAt); err != nil {
		return nil, err
	}
	return newApplier(uc, actor, who, sol, b, i).run(ctx)
}

// Get mengambil ringkasan impor beserta run terakhir dan pemetaan ref.
//
// Required — auth: user (platform admin) atau service milik solution | scope: org:import
func (uc *ImportUseCase) Get(ctx context.Context, actor *principal.Principal, solutionID, importID string) (*dto.ImportResponse, error) {
	if _, err := uc.authorize(ctx, actor, solutionID); err != nil {
		return nil, err
	}
	i, err := uc.deps.Imports.FindByID(ctx, solutionID, importID)
	if err != nil {
		return nil, mapImportError(err)
	}
	resp, err := uc.response(ctx, i)
	if err != nil {
		return nil, mapImportError(err)
	}
	return resp, nil
}

// authorize: platform admin, atau token service milik solution dengan scope org:import. Solution harus
// ada dan aktif, dan bukan solution console.
func (uc *ImportUseCase) authorize(ctx context.Context, actor *principal.Principal, solutionID string) (*solutionentity.Solution, error) {
	switch {
	case isPlatformAdmin(actor):
	case actor.IsService() && actor.SolutionID == solutionID && actor.HasScope(clientconstant.ScopeOrgImport):
	default:
		return nil, mapImportError(domainerr.New(constant.CodeImportForbidden))
	}
	sol, err := uc.deps.Solutions.FindByID(ctx, solutionID)
	if err != nil {
		return nil, mapImportError(err)
	}
	if !sol.IsActive() {
		return nil, mapImportError(domainerr.New(solutionconstant.CodeSolutionNotFound))
	}
	consoleID, err := uc.deps.Console.ConsoleSolutionID(ctx)
	if err != nil && !isDomainCode(err, solutionconstant.CodeSolutionNotFound) {
		return nil, mapImportError(err)
	}
	if sol.ID == consoleID {
		return nil, mapImportError(domainerr.New(constant.CodeImportForbidden))
	}
	return sol, nil
}

// parse menjalankan decoder dan validator murni (tahap 1–2). Galat per path → 422 IMPORT_INVALID.
func (uc *ImportUseCase) parse(actor *principal.Principal, raw []byte) (vo.Bundle, error) {
	b, fieldErrs, err := vo.DecodeBundle(raw)
	if err != nil {
		return vo.Bundle{}, mapImportError(err)
	}
	if len(fieldErrs) == 0 {
		fieldErrs = uc.validator.Validate(b)
	}
	if len(fieldErrs) > 0 {
		return vo.Bundle{}, invalid(fieldErrs)
	}
	if b.ExistingAccounts == vo.ExistingAccountsActivate && !isPlatformAdmin(actor) {
		return vo.Bundle{}, mapImportError(domainerr.New(constant.CodeImportActivateForbidden))
	}
	return b, nil
}

// actorOf — pelaku yang disimpan di impor: id baris client (token service) atau user.
func (uc *ImportUseCase) actorOf(ctx context.Context, actor *principal.Principal) (entity.Actor, error) {
	if actor.IsUser() {
		id := actor.UserID
		return entity.Actor{UserID: &id}, nil
	}
	c, err := uc.deps.Clients.FindByClientID(ctx, actor.ClientID)
	if err != nil {
		return entity.Actor{}, err
	}
	return entity.Actor{ClientID: &c.ID}, nil
}

// response menyusun ringkasan impor dari data tersimpan (detail dan replay).
func (uc *ImportUseCase) response(ctx context.Context, i *entity.Import) (*dto.ImportResponse, error) {
	run, err := uc.deps.Imports.LastRun(ctx, i.ID)
	if err != nil {
		return nil, err
	}
	refs, err := uc.deps.Refs.FindByImport(ctx, i.ID)
	if err != nil {
		return nil, err
	}
	resp := toImportResponse(i, run)
	for _, r := range refs {
		addRef(&resp.Refs, r.EntityType, r.ExternalRef, r.PlatformID)
	}
	return &resp, nil
}

// Schema mengembalikan JSON Schema bundle versi tersebut (kontrak resmi).
//
// Required — auth: user / service (token valid apa pun) | scope: -
func (uc *ImportUseCase) Schema(version string) ([]byte, error) {
	raw, ok := schema.ByVersion(version)
	if !ok {
		return nil, mapImportError(domainerr.New(constant.CodeImportSchemaUnsupported))
	}
	return raw, nil
}
