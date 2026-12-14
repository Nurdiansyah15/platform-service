package authz

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"

	"platform-service/internal/app/apperror"
	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	"platform-service/internal/app/principal"
	"platform-service/internal/domain/authz/constant"
	"platform-service/internal/domain/authz/entity"
	"platform-service/internal/domain/authz/event"
	"platform-service/internal/domain/authz/valueobject"
	domainerr "platform-service/internal/domain/errors"
	orgconstant "platform-service/internal/domain/organization/constant"
	orgservice "platform-service/internal/domain/organization/service"
	roleconstant "platform-service/internal/domain/role/constant"
	roleentity "platform-service/internal/domain/role/entity"
)

// BulkAssign memberi / mencabut satu role untuk banyak user. Setiap user diproses dalam
// transaksi sendiri: kegagalan satu user tidak membatalkan yang lain. Kesalahan yang berlaku
// untuk semua (role, scope, izin) menolak seluruh request.
//
// Required — auth: user (platform admin / member dengan permission role.assign di scope tsb) atau service milik solution role | scope: roles:write
func (uc *AuthzUseCase) BulkAssign(ctx context.Context, actor *principal.Principal, companyID string, req dto.BulkRoleAssignmentRequest) (*dto.BulkRoleAssignmentResponse, error) {
	if err := uc.access.EnsureCanAccess(ctx, cleanupAccessor(actor), companyID); err != nil {
		return nil, mapAuthzDomainError(err)
	}
	// Mencabut tidak terhalang gate.
	load := uc.assignableRole
	if req.Operation == dto.BulkOperationAssign {
		load = uc.roleForAssign
	}
	r, err := load(ctx, actor, companyID, req.RoleID)
	if err != nil {
		return nil, mapAuthzDomainError(err)
	}
	// Validasi awal di luar transaksi; diulang per user setelah role dikunci.
	if err := uc.precheckBulk(ctx, actor, companyID, r, req); err != nil {
		return nil, mapAuthzDomainError(err)
	}

	resp := &dto.BulkRoleAssignmentResponse{Results: []dto.BulkRoleAssignmentResult{}}
	seen := map[string]bool{}
	for _, userID := range req.UserIDs {
		if seen[userID] {
			continue
		}
		seen[userID] = true
		status, err := uc.bulkOne(ctx, actor, companyID, userID, r, req)
		result := dto.BulkRoleAssignmentResult{UserID: userID, Status: status}
		if err != nil {
			var ae *apperror.AppError
			mapped := mapAuthzDomainError(err)
			if !errors.As(mapped, &ae) || ae.Code == apperror.CodeInternal {
				return nil, mapped
			}
			result.Status, result.ErrorCode = dto.BulkStatusFailed, &ae.Message
			resp.Failed++
		} else {
			resp.Succeeded++
		}
		resp.Results = append(resp.Results, result)
	}
	return resp, nil
}

func (uc *AuthzUseCase) precheckBulk(ctx context.Context, actor *principal.Principal, companyID string, r *roleentity.Role, req dto.BulkRoleAssignmentRequest) error {
	roleScopes, err := uc.deps.RolePermissions.ScopeTypes(ctx, r.ID)
	if err != nil {
		return err
	}
	values := req.ScopeValues
	if req.Operation == dto.BulkOperationAssign {
		if values, _, err = uc.resolveScopeValues(ctx, r.SolutionID, companyID, roleScopes, req.ScopeValues, req.ScopeLabels); err != nil {
			return err
		}
	}
	if err := uc.ensureCanAssign(ctx, actor, companyID, r.SolutionID, assignScope(companyID, roleScopes, values)); err != nil {
		return err
	}
	if req.Operation != dto.BulkOperationAssign {
		return nil
	}
	return uc.ensureCanGrant(ctx, actor, companyID, r, roleScopes, values)
}

func (uc *AuthzUseCase) bulkOne(ctx context.Context, actor *principal.Principal, companyID, userID string, r *roleentity.Role, req dto.BulkRoleAssignmentRequest) (string, error) {
	status := dto.BulkStatusUnchanged
	err := uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		if req.Operation == dto.BulkOperationAssign {
			if err := uc.lockMember(ctx, companyID, userID); err != nil {
				return err
			}
			if err := uc.deps.Seats.Reserve(ctx, companyID, r.SolutionID, userID); err != nil {
				return err
			}
			_, created, err := uc.assign(ctx, actor, companyID, userID, r, req.ScopeValues, req.ScopeLabels)
			if err != nil {
				return err
			}
			if created {
				status = dto.BulkStatusAssigned
			}
			return nil
		}

		if err := uc.lockMemberIfAny(ctx, companyID, userID); err != nil {
			return err
		}
		items, err := uc.deps.Assignments.ListByMember(ctx, companyID, userID, r.SolutionID)
		if err != nil {
			return err
		}
		for _, a := range items {
			// scope_values tidak dikirim = cabut role ini di semua scope.
			if a.RoleID != r.ID || (req.ScopeValues != nil && !maps.Equal(a.Scopes, normalizeScopes(req.ScopeValues))) {
				continue
			}
			if err := uc.revoke(ctx, actor, a); err != nil {
				return err
			}
			status = dto.BulkStatusRevoked
		}
		return nil
	})
	return status, err
}

// ReplaceAssignments mengganti seluruh role user pada satu solution secara atomik. Hak pemberi
// diperiksa untuk setiap assignment yang ditambah maupun dicabut. Assignment dengan role dan
// nilai scope yang sama dipertahankan (label lamanya tidak diubah).
//
// Required — auth: user (platform admin / member dengan permission role.assign di scope tsb) atau service | scope: roles:write
func (uc *AuthzUseCase) ReplaceAssignments(ctx context.Context, actor *principal.Principal, companyID, userID string,
	q dto.SolutionFilterQuery, req dto.ReplaceRoleAssignmentsRequest) ([]dto.RoleAssignmentDetailResponse, error) {
	if err := uc.access.EnsureCanAccess(ctx, cleanupAccessor(actor), companyID); err != nil {
		return nil, mapAuthzDomainError(err)
	}
	solutionID, err := uc.targetSolution(ctx, actor, q)
	if err != nil {
		return nil, mapAuthzDomainError(err)
	}

	// Urut role ID agar dua request tidak saling mengunci (deadlock).
	wanted := slices.Clone(req.Assignments)
	for i := range wanted {
		wanted[i].RoleID = canonicalUUID(wanted[i].RoleID)
		wanted[i].ScopeValues = normalizeScopes(wanted[i].ScopeValues)
	}
	slices.SortStableFunc(wanted, func(a, b dto.CreateRoleAssignmentRequest) int { return strings.Compare(a.RoleID, b.RoleID) })

	err = uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		if err := uc.lockMember(ctx, companyID, userID); err != nil {
			return err
		}
		current, err := uc.deps.Assignments.ListByMember(ctx, companyID, userID, solutionID)
		if err != nil {
			return err
		}
		kept := make([]bool, len(current))
		for i, w := range wanted {
			for _, prev := range wanted[:i] {
				if sameAssignment(prev.RoleID, prev.ScopeValues, w.RoleID, w.ScopeValues) {
					return domainerr.New(constant.CodeAssignmentDuplicate)
				}
			}
			idx := slices.IndexFunc(current, func(a *entity.RoleAssignment) bool {
				return sameAssignment(a.RoleID, a.Scopes, w.RoleID, w.ScopeValues)
			})
			if idx >= 0 {
				kept[idx] = true
				continue
			}
			r, err := uc.roleForAssign(ctx, actor, companyID, w.RoleID)
			if err != nil {
				return err
			}
			if r.SolutionID != solutionID {
				return domainerr.New(constant.CodeAssignmentRoleUnavailable)
			}
			if err := uc.deps.Seats.Reserve(ctx, companyID, solutionID, userID); err != nil {
				return err
			}
			_, created, err := uc.assign(ctx, actor, companyID, userID, r, w.ScopeValues, w.ScopeLabels)
			if err != nil {
				return err
			}
			if !created {
				return domainerr.New(constant.CodeAssignmentDuplicate)
			}
		}
		for i, a := range current {
			if kept[i] {
				continue
			}
			if err := uc.revoke(ctx, actor, a); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, mapAuthzDomainError(err)
	}
	items, err := uc.deps.Query.ListForMember(ctx, port.RoleAssignmentListReadQuery{CompanyID: companyID, UserID: userID, SolutionID: &solutionID})
	if err != nil {
		return nil, mapAuthzDomainError(err)
	}
	return items, nil
}

// UpdateAssignment mengganti nilai / label scope assignment. Assignment lama dicabut dan yang baru
// dibuat (ID baru) dalam satu transaksi, sehingga hak pelaku diperiksa untuk keduanya dan event
// deleted / created yang tiba tidak berurutan tidak saling membatalkan. Tanpa perubahan → tetap.
//
// Required — auth: user (platform admin / member dengan permission role.assign di scope lama & baru) atau service milik solution role | scope: roles:write
func (uc *AuthzUseCase) UpdateAssignment(ctx context.Context, actor *principal.Principal, assignmentID string, req dto.UpdateRoleAssignmentRequest) (*dto.RoleAssignmentResponse, error) {
	seen, err := uc.visibleAssignment(ctx, actor, assignmentID)
	if err != nil {
		return nil, err
	}
	var result *entity.RoleAssignment
	err = uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		if err := uc.lockMember(ctx, seen.CompanyID, seen.UserID); err != nil {
			return err
		}
		a, err := uc.deps.Assignments.FindByID(ctx, seen.ID)
		if err != nil {
			return err
		}
		r, err := uc.roleForAssign(ctx, actor, a.CompanyID, a.RoleID)
		if err != nil {
			return err
		}
		values, labels := a.Scopes, a.Labels
		if req.ScopeValues != nil {
			values = normalizeScopes(req.ScopeValues)
			if !maps.Equal(values, a.Scopes) {
				labels = nil
			}
		}
		if req.ScopeLabels != nil {
			labels = req.ScopeLabels
		}
		if maps.Equal(values, a.Scopes) && maps.Equal(labels, a.Labels) {
			roleScopes, err := uc.deps.RolePermissions.ScopeTypes(ctx, a.RoleID)
			if err != nil {
				return err
			}
			result = a
			return uc.ensureCanAssign(ctx, actor, a.CompanyID, a.Role.SolutionID, assignScope(a.CompanyID, roleScopes, a.Scopes))
		}
		if err := uc.revoke(ctx, actor, a); err != nil {
			return err
		}
		next, created, err := uc.assign(ctx, actor, a.CompanyID, a.UserID, r, values, labels)
		if err != nil {
			return err
		}
		if !created {
			return domainerr.New(constant.CodeAssignmentDuplicate)
		}
		result = next
		return nil
	})
	if err != nil {
		return nil, mapAuthzDomainError(err)
	}
	return toAssignmentResponse(result), nil
}

// visibleAssignment memuat assignment; milik company yang tidak bisa diakses (atau role solution
// lain untuk token service) → 404.
func (uc *AuthzUseCase) visibleAssignment(ctx context.Context, actor *principal.Principal, id string) (*entity.RoleAssignment, error) {
	notFound := mapAuthzDomainError(domainerr.New(constant.CodeAssignmentNotFound))
	a, err := uc.deps.Assignments.FindByID(ctx, id)
	if err != nil {
		return nil, mapAuthzDomainError(err)
	}
	if err := uc.access.EnsureCanAccess(ctx, cleanupAccessor(actor), a.CompanyID); err != nil {
		if isDomainCode(err, orgconstant.CodeCompanyAccessDenied) {
			return nil, notFound
		}
		return nil, mapAuthzDomainError(err)
	}
	if actor.IsService() && actor.SolutionID != a.Role.SolutionID {
		return nil, notFound
	}
	return a, nil
}

// lockMemberIfAny seperti lockMember, tetapi bukan member bukan kesalahan (pencabutan).
func (uc *AuthzUseCase) lockMemberIfAny(ctx context.Context, companyID, userID string) error {
	if err := uc.lockMember(ctx, companyID, userID); err != nil && !isDomainCode(err, constant.CodeAssignmentNotMember) {
		return err
	}
	return nil
}

func toAssignmentResponse(a *entity.RoleAssignment) *dto.RoleAssignmentResponse {
	return &dto.RoleAssignmentResponse{
		ID: a.ID, CompanyID: a.CompanyID, UserID: a.UserID, RoleID: a.RoleID, RoleCode: a.Role.Code, SolutionID: a.Role.SolutionID,
		ScopeValues: a.Scopes, ScopeLabels: a.Labels, CreatedAt: a.CreatedAt,
	}
}

// cleanupAccessor — jalur yang dapat mencabut role melewati gate di AccessPolicy; pemberian tetap
// terkena gate di roleForAssign.
func cleanupAccessor(actor *principal.Principal) orgservice.Accessor {
	return accessorOf(actor).WithoutGate()
}

// roleForAssign — assignableRole, dan company boleh memakai solution role (gate langganan).
func (uc *AuthzUseCase) roleForAssign(ctx context.Context, actor *principal.Principal, companyID, roleID string) (*roleentity.Role, error) {
	r, err := uc.assignableRole(ctx, actor, companyID, roleID)
	if err != nil {
		return nil, err
	}
	if err := uc.deps.Gate.Ensure(ctx, companyID, r.SolutionID); err != nil {
		return nil, err
	}
	return r, nil
}

// assignableRole memuat role yang boleh diberikan di company: custom role hanya di company
// pemilik; token service hanya role solution-nya.
func (uc *AuthzUseCase) assignableRole(ctx context.Context, actor *principal.Principal, companyID, roleID string) (*roleentity.Role, error) {
	r, err := uc.deps.Roles.FindByID(ctx, roleID)
	if err != nil {
		if isDomainCode(err, roleconstant.CodeRoleNotFound) {
			return nil, domainerr.New(constant.CodeAssignmentRoleUnavailable)
		}
		return nil, err
	}
	if (!r.IsGlobal() && !r.IsOwnedBy(companyID)) || (actor.IsService() && actor.SolutionID != r.SolutionID) {
		return nil, domainerr.New(constant.CodeAssignmentRoleUnavailable)
	}
	return r, nil
}

// assign memberi role ke user (panggil di dalam transaksi). created=false bila kombinasi role +
// nilai scope sudah ada.
func (uc *AuthzUseCase) assign(ctx context.Context, actor *principal.Principal, companyID, userID string, r *roleentity.Role,
	rawValues, rawLabels map[string]string) (*entity.RoleAssignment, bool, error) {
	p, err := uc.prepareRole(ctx, r)
	if err != nil {
		return nil, false, err
	}
	return uc.assignPrepared(ctx, actor, companyID, userID, p, rawValues, rawLabels)
}

// prepareRole mengunci role lalu memuat scope_type, permission, dan status company_admin-nya. Kunci role
// sebelum membaca scope_type-nya: perubahan permission role yang berjalan bersamaan tidak boleh membuat
// nilai scope assignment ini tidak lengkap.
func (uc *AuthzUseCase) prepareRole(ctx context.Context, r *roleentity.Role) (*preparedRole, error) {
	if err := uc.deps.Roles.Lock(ctx, r.ID); err != nil {
		if isDomainCode(err, roleconstant.CodeRoleNotFound) {
			return nil, domainerr.New(constant.CodeAssignmentRoleUnavailable)
		}
		return nil, err
	}
	roleScopes, err := uc.deps.RolePermissions.ScopeTypes(ctx, r.ID)
	if err != nil {
		return nil, err
	}
	grants, err := uc.deps.RolePermissions.Grants(ctx, r.ID)
	if err != nil {
		return nil, err
	}
	isAdmin, err := uc.deps.CompanyAdmin.IsCompanyAdminRole(ctx, r)
	if err != nil {
		return nil, err
	}
	return &preparedRole{role: r, scopes: roleScopes, grants: grants, isAdmin: isAdmin}, nil
}

// preparedRole — role yang sudah dikunci beserta scope_type, permission, dan status company_admin-nya.
// Berlaku selama transaksi yang memegang kunci role.
type preparedRole struct {
	role    *roleentity.Role
	scopes  []string
	grants  []roleentity.PermissionGrant
	isAdmin bool
}

// assignPrepared — bagian assign setelah role dikunci: nilai scope, izin pelaku, simpan, event, dan
// role turunan company_admin.
func (uc *AuthzUseCase) assignPrepared(ctx context.Context, actor *principal.Principal, companyID, userID string, p *preparedRole,
	rawValues, rawLabels map[string]string) (*entity.RoleAssignment, bool, error) {
	r := p.role
	values, labels, err := uc.resolveScopeValues(ctx, r.SolutionID, companyID, p.scopes, rawValues, rawLabels)
	if err != nil {
		return nil, false, err
	}
	if err := uc.ensureCanAssign(ctx, actor, companyID, r.SolutionID, assignScope(companyID, p.scopes, values)); err != nil {
		return nil, false, err
	}
	if err := uc.ensureCanGrantWith(ctx, actor, companyID, r, p.scopes, p.grants, values); err != nil {
		return nil, false, err
	}

	now := uc.now()
	a := entity.NewRoleAssignment(companyID, userID, r.ID, values, labels, now)
	a.Role = entity.AssignedRole{SolutionID: r.SolutionID, Code: r.Code.Value()}
	created, err := uc.deps.Assignments.CreateIfAbsent(ctx, a)
	if err != nil || !created {
		return nil, false, err
	}
	if err := uc.deps.Outbox.Append(ctx, assignmentEvent(event.TypeRoleAssignmentCreated, a, now)); err != nil {
		return nil, false, err
	}
	if p.isAdmin {
		if err := uc.deps.CompanyAdmin.GrantLinkedRoles(ctx, companyID, userID, now); err != nil {
			return nil, false, err
		}
	}
	return a, true, nil
}

// revoke mencabut satu assignment setelah memeriksa izin pelaku (panggil di dalam transaksi).
func (uc *AuthzUseCase) revoke(ctx context.Context, actor *principal.Principal, a *entity.RoleAssignment) error {
	roleScopes, err := uc.deps.RolePermissions.ScopeTypes(ctx, a.RoleID)
	if err != nil {
		return err
	}
	if err := uc.ensureCanAssign(ctx, actor, a.CompanyID, a.Role.SolutionID, assignScope(a.CompanyID, roleScopes, a.Scopes)); err != nil {
		return err
	}
	if !isPlatformAdmin(actor) && a.Role.Code == constant.CompanyAdminRoleCode {
		consoleID, err := uc.deps.Console.ConsoleSolutionID(ctx)
		if err != nil {
			return err
		}
		if a.Role.SolutionID == consoleID {
			if err := uc.deps.CompanyAdmin.EnsureNotLast(ctx, a.CompanyID, a.UserID); err != nil {
				return err
			}
		}
	}
	if err := uc.deps.Assignments.Delete(ctx, a.ID); err != nil {
		return err
	}
	return uc.deps.Outbox.Append(ctx, assignmentEvent(event.TypeRoleAssignmentDeleted, a, uc.now()))
}

// lockMember mengunci keanggotaan sampai transaksi selesai; bukan member → CodeAssignmentNotMember.
// Role boleh disiapkan untuk member invited / suspended, tetapi baru berlaku saat active.
func (uc *AuthzUseCase) lockMember(ctx context.Context, companyID, userID string) error {
	m, err := uc.deps.Members.FindForUpdate(ctx, companyID, userID)
	if err != nil {
		if isDomainCode(err, orgconstant.CodeMemberNotFound) {
			return domainerr.New(constant.CodeAssignmentNotMember)
		}
		return err
	}
	if m.IsRemoved() {
		return domainerr.New(constant.CodeAssignmentNotMember)
	}
	return nil
}

// targetSolution — token service memakai solution client; token user wajib menyebut solution_id.
func (uc *AuthzUseCase) targetSolution(ctx context.Context, actor *principal.Principal, q dto.SolutionFilterQuery) (string, error) {
	solutionID := actor.SolutionID
	if !actor.IsService() {
		if q.SolutionID == nil {
			return "", domainerr.New(constant.CodeSolutionRequired)
		}
		solutionID = *q.SolutionID
	}
	if _, err := uc.deps.Solutions.FindByID(ctx, solutionID); err != nil {
		return "", err
	}
	return solutionID, nil
}

func sameAssignment(roleA string, a map[string]string, roleB string, b map[string]string) bool {
	return roleA == roleB && maps.Equal(a, b)
}

// normalizeScopes menyamakan bentuk nilai scope dari request dengan yang tersimpan (tanpa spasi;
// UUID branch bentuk baku), agar bisa dibandingkan.
func normalizeScopes(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		v = strings.TrimSpace(v)
		if k == valueobject.ScopeBranch.String() {
			v = canonicalUUID(v)
		}
		out[k] = v
	}
	return out
}

func canonicalUUID(raw string) string {
	if id, err := uuid.Parse(raw); err == nil {
		return id.String()
	}
	return raw
}

func isPlatformAdmin(p *principal.Principal) bool { return p.IsUser() && p.IsPlatformAdmin }
