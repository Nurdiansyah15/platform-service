package solutionimport

import (
	"errors"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"platform-service/internal/app/apperror"
	"platform-service/internal/app/dto"
	"platform-service/internal/app/principal"
	authzconstant "platform-service/internal/domain/authz/constant"
	entconstant "platform-service/internal/domain/entitlement/constant"
	domainerr "platform-service/internal/domain/errors"
	orgconstant "platform-service/internal/domain/organization/constant"
	orgvo "platform-service/internal/domain/organization/valueobject"
	roleconstant "platform-service/internal/domain/role/constant"
	solutionconstant "platform-service/internal/domain/solution/constant"
	"platform-service/internal/domain/solutionimport/constant"
	"platform-service/internal/domain/solutionimport/entity"
	vo "platform-service/internal/domain/solutionimport/valueobject"
	subconstant "platform-service/internal/domain/subscription/constant"
	userconstant "platform-service/internal/domain/user/constant"
	userentity "platform-service/internal/domain/user/entity"
)

// invalid — 422 IMPORT_INVALID dengan daftar {path, code} terurut.
func invalid(errs vo.FieldErrors) error {
	return apperror.New(apperror.CodeImportInvalid, string(constant.CodeImportInvalid), toFieldErrors(errs.Sort()))
}

func toFieldErrors(errs vo.FieldErrors) []dto.ImportFieldError {
	out := make([]dto.ImportFieldError, 0, len(errs))
	for _, e := range errs {
		out = append(out, dto.ImportFieldError{Path: e.Path, Code: string(e.Code)})
	}
	return out
}

func mapImportError(err error) error {
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae
	}
	var de *domainerr.DomainError
	if !errors.As(err, &de) {
		return apperror.Internal(string(apperror.CodeInternal), err)
	}
	msg := string(de.Code)
	switch de.Code {
	case constant.CodeImportMalformed:
		return apperror.BadRequest(msg, err)
	case constant.CodeImportSchemaUnsupported:
		return apperror.New(apperror.CodeImportSchemaUnsupported, msg, nil)
	case constant.CodeImportTooLarge:
		return apperror.New(apperror.CodeImportTooLarge, msg, nil)
	case constant.CodeImportNotFound:
		return apperror.New(apperror.CodeImportNotFound, msg, nil)
	case constant.CodeImportInProgress:
		return apperror.New(apperror.CodeImportInProgress, msg, nil)
	case constant.CodeImportAlreadyCompleted:
		return apperror.New(apperror.CodeImportAlreadyCompleted, msg, nil)
	case constant.CodeImportStale:
		return apperror.New(apperror.CodeImportStale, msg, nil)
	case constant.CodeImportRevertBlocked:
		return apperror.New(apperror.CodeImportRevertBlocked, msg, nil)
	case constant.CodeImportCompanyTaken, constant.CodeImportRefConflict, constant.CodeImportStatusInvalid:
		return apperror.Conflict(msg, err)
	case constant.CodeImportForbidden, constant.CodeImportActivateForbidden:
		return apperror.Forbidden(msg)
	case solutionconstant.CodeSolutionNotFound:
		return apperror.NotFound(msg)
	default:
		return apperror.Internal(msg, err)
	}
}

// fieldCodeOf memetakan galat domain saat menulis ke kode per path (dan sub-path relatif terhadap item).
func fieldCodeOf(err error) (constant.FieldCode, string, bool) {
	var de *domainerr.DomainError
	if !errors.As(err, &de) {
		return "", "", false
	}
	switch de.Code {
	case orgconstant.CodeCompanySlugDuplicate:
		return constant.SlugTaken, "slug", true
	case orgconstant.CodeBranchCodeDuplicate:
		return constant.BranchCodeDuplicate, "code", true
	case orgconstant.CodeCompanyNameInvalid, orgconstant.CodeOrgNameInvalid, userconstant.CodeUserNameInvalid, roleconstant.CodeRoleNameInvalid:
		return constant.FieldInvalid, "name", true
	case orgconstant.CodeCompanySlugInvalid:
		return constant.FieldInvalid, "slug", true
	case orgconstant.CodeOrgCodeInvalid, roleconstant.CodeRoleCodeInvalid:
		return constant.FieldInvalid, "code", true
	case orgconstant.CodeOrgStatusInvalid, orgconstant.CodeMemberStatusInvalid, orgconstant.CodeMemberTransitionInvalid:
		return constant.FieldInvalid, "", true
	case orgconstant.CodeTimezoneInvalid:
		return constant.FieldInvalid, "", true
	case userconstant.CodeUserEmailDuplicate:
		return constant.IdentifierDuplicate, "email", true
	case userconstant.CodeUserPhoneDuplicate:
		return constant.IdentifierDuplicate, "phone", true
	case userconstant.CodeUserUsernameDuplicate:
		return constant.IdentifierDuplicate, "username", true
	case userconstant.CodeUserEmailInvalid, userconstant.CodeUserPhoneInvalid, userconstant.CodeUserUsernameInvalid:
		return constant.IdentifierInvalid, "", true
	case userconstant.CodeUserIdentifierRequired:
		return constant.IdentifierRequired, "", true
	case roleconstant.CodeRoleCodeDuplicate:
		return constant.RoleCodeDuplicate, "code", true
	case roleconstant.CodeRolePermissionUnknown:
		return constant.PermissionUnknown, "permissions", true
	case roleconstant.CodeRolePermissionDeprecated:
		return constant.PermissionDeprecated, "permissions", true
	case roleconstant.CodeRolePermissionDuplicate:
		return constant.PermissionDuplicate, "permissions", true
	case roleconstant.CodeRolePermissionScopeInvalid, roleconstant.CodeRolePermissionScopeNotAllowed:
		return constant.ScopeNotAllowed, "permissions", true
	case subconstant.CodeSubscriptionPlanUnavailable:
		return constant.PlanUnknown, "plan_code", true
	case subconstant.CodeSubscriptionCycleUnavailable:
		return constant.CycleUnknown, "cycle", true
	case subconstant.CodeSubscriptionPeriodInvalid:
		return constant.PeriodInvalid, "", true
	case subconstant.CodeSubscriptionAlreadyLive:
		return constant.SubscriptionLiveExists, "", true
	case subconstant.CodeSubscriptionStatusInvalid, subconstant.CodeSubscriptionTrialUnavailable, subconstant.CodeSubscriptionTrialUsed:
		return constant.FieldInvalid, "status", true
	case subconstant.CodeSubscriptionRequired:
		return constant.SubscriptionRequired, "", true
	case entconstant.CodeSeatLimitReached:
		return constant.SeatLimitReached, "", true
	case entconstant.CodeBranchLimitReached:
		return constant.BranchLimitReached, "", true
	case authzconstant.CodeAssignmentScopeMissing, authzconstant.CodeAssignmentScopeUnexpected:
		return constant.ScopeValuesIncomplete, "scope_values", true
	case authzconstant.CodeScopeInvalid, authzconstant.CodeScopeTypeInvalid:
		return constant.FieldInvalid, "scope_values", true
	case orgconstant.CodeBranchNotActiveForSolution, orgconstant.CodeBranchInactive:
		return constant.BranchNotActive, "", true
	case authzconstant.CodeAssignmentRoleUnavailable:
		return constant.RoleForeign, "role", true
	case authzconstant.CodeAssignmentNotMember:
		return constant.AssignmentUserNotActive, "user_ref", true
	case authzconstant.CodeLastCompanyAdmin:
		return constant.OwnerNotActive, "", true
	case roleconstant.CodeRoleScopeInUse:
		return constant.ScopeValuesIncomplete, "permissions", true
	}
	return "", "", false
}

func isDomainCode(err error, code domainerr.Code) bool {
	var de *domainerr.DomainError
	return errors.As(err, &de) && de.Code == code
}

func index(path string, i int) string { return path + "[" + strconv.Itoa(i) + "]" }

func joinPath(path, sub string) string {
	if sub == "" {
		return path
	}
	return path + "." + sub
}

func isPlatformAdmin(p *principal.Principal) bool { return p.IsUser() && p.IsPlatformAdmin }

func inviterOf(actor *principal.Principal) *string {
	if !actor.IsUser() {
		return nil
	}
	id := actor.UserID
	return &id
}

func toImportResponse(i *entity.Import, run *entity.Run) dto.ImportResponse {
	return dto.ImportResponse{
		ImportID: i.ID, Status: string(i.Status), CompanyID: i.CompanyID, Mode: string(i.Mode), SourceSystem: i.SourceSystem,
		SourceInstance: i.SourceInstance, CompanyRef: i.CompanyRef, Valid: true, Run: run.Run, BundleHash: run.BundleHash,
		ExportedAt: run.ExportedAt, Counts: run.Counts, Warnings: toFieldErrors(run.Warnings),
		Refs: dto.ImportRefs{
			Company: map[string]*string{}, Branches: map[string]*string{}, Roles: map[string]*string{}, Users: map[string]*string{},
		},
		CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt, CompletedAt: i.CompletedAt, RevertedAt: i.RevertedAt,
	}
}

// addRef — penugasan tidak dikembalikan di refs (id-nya bukan pegangan solution).
func addRef(r *dto.ImportRefs, t entity.EntityType, ref, platformID string) {
	id := platformID
	switch t {
	case entity.EntityCompany:
		r.Company[ref] = &id
	case entity.EntityBranch:
		r.Branches[ref] = &id
	case entity.EntityRole:
		r.Roles[ref] = &id
	case entity.EntityUser:
		r.Users[ref] = &id
	}
}

// slugBaseMax — sisakan ruang untuk akhiran bentrok ("-9999") di bawah batas slug company.
const slugBaseMax = orgconstant.SlugMaxLength - 10

// deriveSlug menurunkan slug dari nama: huruf tanpa diakritik, angka, dan "-".
func deriveSlug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range norm.NFD.String(strings.ToLower(name)) {
		switch {
		case unicode.Is(unicode.Mn, r):
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
		default:
			dash = true
		}
		if b.Len() >= slugBaseMax {
			break
		}
	}
	s := strings.Trim(b.String(), "-")
	if len(s) > slugBaseMax {
		s = strings.Trim(s[:slugBaseMax], "-")
	}
	if s == "" {
		return "company"
	}
	return s
}

// freeSlug — base bila belum dipakai, selain itu base-2, base-3, ... yang pertama kosong.
func freeSlug(base string, taken []string) string {
	if !contains(taken, base) {
		return base
	}
	for n := 2; ; n++ {
		s := base + "-" + strconv.Itoa(n)
		if !contains(taken, s) {
			return s
		}
	}
}

func contains(list []string, s string) bool { return slices.Contains(list, s) }

func appendNonEmpty(list []string, s string) []string {
	if s == "" {
		return list
	}
	return append(list, s)
}

func sharesIdentifier(a, b userentity.Identifiers) bool {
	return (a.Email.Value() != "" && a.Email == b.Email) ||
		(a.Phone.Value() != "" && a.Phone == b.Phone) ||
		(a.Username.Value() != "" && a.Username == b.Username)
}

func hasIdentifier(ids userentity.Identifiers) bool {
	return ids.Email.Value() != "" || ids.Phone.Value() != "" || ids.Username.Value() != ""
}

// Identitas ref (R5): yang tidak boleh berubah untuk ref yang sama.
func companyIdentity(ref string) string    { return vo.ValueHash("company:" + ref) }
func branchIdentity(code string) string    { return vo.ValueHash("branch:" + code) }
func roleIdentity(code string) string      { return vo.ValueHash("role:" + code) }
func assignmentIdentity(ref string) string { return vo.ValueHash("assignment:" + ref) }

// memberHash — hash status keanggotaan; inactive disamakan dengan tanpa keanggotaan.
func memberHash(s orgvo.MemberStatus) string {
	if s == orgvo.MemberStatusInactive {
		s = ""
	}
	return vo.ValueHash(string(s))
}

// subscriptionHash — hash langganan bundle; "" = tanpa langganan.
func subscriptionHash(s *vo.Subscription) string {
	if s == nil {
		return ""
	}
	trial := ""
	if s.TrialEndsAt != nil {
		trial = s.TrialEndsAt.UTC().Format(time.RFC3339)
	}
	return vo.ValueHash(strings.Join([]string{
		s.PlanCode, s.Cycle, s.Status, s.CurrentPeriodStart.UTC().Format(time.RFC3339),
		s.CurrentPeriodEnd.UTC().Format(time.RFC3339), trial,
	}, "|"))
}

// clearable — nil (tidak diisi bundle) menjadi "" agar nilai platform dikosongkan.
func clearable(v *string) *string {
	if v == nil {
		empty := ""
		return &empty
	}
	return v
}

// currentPermissionsHash — permissionsHash untuk permission role di platform ({code: scope_type}).
func currentPermissionsHash(current map[string]string) string {
	perms := make([]vo.RolePermission, 0, len(current))
	for code, scope := range current {
		perms = append(perms, vo.RolePermission{Code: code, ScopeType: scope})
	}
	return permissionsHash(perms)
}

// identityHash — hash identifier ternormalisasi user (R5); nilainya tidak disimpan.
func identityHash(ids userentity.Identifiers) string {
	return vo.ValueHash("user:e=" + ids.Email.Value() + "|p=" + ids.Phone.Value() + "|u=" + ids.Username.Value())
}

func optionalHash(v *string) string {
	if v == nil {
		return vo.ValueHash("")
	}
	return vo.ValueHash(*v)
}

// permissionsHash — hash daftar permission role tanpa memandang urutan.
func permissionsHash(perms []vo.RolePermission) string {
	items := make([]string, 0, len(perms))
	for _, p := range perms {
		scope := p.ScopeType
		if scope == "" {
			scope = vo.ScopeCompany
		}
		items = append(items, p.Code+"@"+scope)
	}
	sort.Strings(items)
	return vo.ValueHash(strings.Join(items, ","))
}
