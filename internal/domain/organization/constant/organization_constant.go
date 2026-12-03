package constant

import domainerr "platform-service/internal/domain/errors"

const (
	CodeCompanyNotFound      domainerr.Code = "DOMAIN_COMPANY_NOT_FOUND"
	CodeCompanySlugDuplicate domainerr.Code = "DOMAIN_COMPANY_SLUG_DUPLICATE"
	CodeCompanySlugInvalid   domainerr.Code = "DOMAIN_COMPANY_SLUG_INVALID"
	CodeCompanyNameInvalid   domainerr.Code = "DOMAIN_COMPANY_NAME_INVALID"
	CodeCompanyStatusInvalid domainerr.Code = "DOMAIN_COMPANY_STATUS_INVALID"
	CodeCompanyAccessDenied  domainerr.Code = "DOMAIN_COMPANY_ACCESS_DENIED"
	CodeCompanyNotSelected   domainerr.Code = "DOMAIN_COMPANY_NOT_SELECTED"
	// CodeCompanyNotActive — company suspended / closed; token user member-nya ditolak.
	CodeCompanyNotActive domainerr.Code = "DOMAIN_COMPANY_NOT_ACTIVE"
	// CodeCompanyStatusForbidden — status company hanya boleh diubah platform admin.
	CodeCompanyStatusForbidden   domainerr.Code = "DOMAIN_COMPANY_STATUS_FORBIDDEN"
	CodeCompanyPersistenceFailed domainerr.Code = "DOMAIN_COMPANY_PERSISTENCE_FAILED"
	CodeCompanyQueryFailed       domainerr.Code = "DOMAIN_COMPANY_QUERY_FAILED"

	CodeMemberNotFound      domainerr.Code = "DOMAIN_COMPANY_MEMBER_NOT_FOUND"
	CodeMemberAlreadyExists domainerr.Code = "DOMAIN_COMPANY_MEMBER_ALREADY_EXISTS"
	CodeMemberStatusInvalid domainerr.Code = "DOMAIN_COMPANY_MEMBER_STATUS_INVALID"
	// CodeMemberTransitionInvalid — perubahan status yang butuh persetujuan pemilik akun.
	CodeMemberTransitionInvalid domainerr.Code = "DOMAIN_COMPANY_MEMBER_TRANSITION_INVALID"
	// CodeMemberSelfForbidden — tidak boleh men-suspend / mengeluarkan diri sendiri.
	CodeMemberSelfForbidden    domainerr.Code = "DOMAIN_COMPANY_MEMBER_SELF_FORBIDDEN"
	CodeInvitationNotFound     domainerr.Code = "DOMAIN_COMPANY_INVITATION_NOT_FOUND"
	CodeInvitationExpired      domainerr.Code = "DOMAIN_COMPANY_INVITATION_EXPIRED"
	CodeMemberUserNotFound     domainerr.Code = "DOMAIN_COMPANY_MEMBER_USER_NOT_FOUND"
	CodeMemberIdentityRequired domainerr.Code = "DOMAIN_COMPANY_MEMBER_IDENTITY_REQUIRED"

	CodeBranchNotFound      domainerr.Code = "DOMAIN_BRANCH_NOT_FOUND"
	CodeBranchCodeDuplicate domainerr.Code = "DOMAIN_BRANCH_CODE_DUPLICATE"
	// CodeBranchNotActiveForSolution — cabang tidak aktif di solution ber-batas cabang.
	CodeBranchNotActiveForSolution domainerr.Code = "DOMAIN_BRANCH_NOT_ACTIVE_FOR_SOLUTION"
	// CodeBranchInactive — cabang berstatus inactive tidak dapat diaktifkan di solution.
	CodeBranchInactive domainerr.Code = "DOMAIN_BRANCH_INACTIVE"
	// CodeSolutionBranchesNotLimited — solution tidak membatasi cabang; seluruh cabang company aktif.
	CodeSolutionBranchesNotLimited domainerr.Code = "DOMAIN_SOLUTION_BRANCHES_NOT_LIMITED"

	CodeTimezoneInvalid      domainerr.Code = "DOMAIN_ORG_TIMEZONE_INVALID"
	CodeOrgCodeInvalid       domainerr.Code = "DOMAIN_ORG_CODE_INVALID"
	CodeOrgNameInvalid       domainerr.Code = "DOMAIN_ORG_NAME_INVALID"
	CodeOrgStatusInvalid     domainerr.Code = "DOMAIN_ORG_STATUS_INVALID"
	CodeOrgPersistenceFailed domainerr.Code = "DOMAIN_ORG_PERSISTENCE_FAILED"
	CodeOrgQueryFailed       domainerr.Code = "DOMAIN_ORG_QUERY_FAILED"
)

const (
	NameMaxLength     = 255
	SlugMaxLength     = 100
	CodeMaxLength     = 100
	TimezoneMaxLength = 64
)
