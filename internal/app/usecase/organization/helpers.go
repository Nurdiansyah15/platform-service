package organization

import (
	"context"
	"errors"

	"platform-service/internal/app/apperror"
	"platform-service/internal/app/dto"
	"platform-service/internal/app/principal"
	authzconstant "platform-service/internal/domain/authz/constant"
	authzentity "platform-service/internal/domain/authz/entity"
	authzservice "platform-service/internal/domain/authz/service"
	entconstant "platform-service/internal/domain/entitlement/constant"
	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/organization/constant"
	"platform-service/internal/domain/organization/entity"
	orgrepo "platform-service/internal/domain/organization/repository"
	"platform-service/internal/domain/organization/service"
	solutionconstant "platform-service/internal/domain/solution/constant"
	userconstant "platform-service/internal/domain/user/constant"
)

// ensurePermission menegakkan permission platform untuk operasi tulis (lihat
// authzservice.CompanyAdminPolicy). Panggil setelah akses company diperiksa.
func ensurePermission(ctx context.Context, admin *authzservice.CompanyAdminPolicy, actor *principal.Principal, companyID, permission string, scope authzentity.CheckScope) error {
	if err := admin.EnsurePermission(ctx, accessorOf(actor), companyID, permission, scope); err != nil {
		return mapCompanyDomainError(err)
	}
	return nil
}

// accessibleCompany memeriksa akses ke company lalu memastikan company ada.
func accessibleCompany(ctx context.Context, access *service.AccessPolicy, companies orgrepo.CompanyRepository, actor *principal.Principal, companyID string) (*entity.Company, error) {
	if err := access.EnsureCanAccess(ctx, accessorOf(actor), companyID); err != nil {
		return nil, mapCompanyDomainError(err)
	}
	c, err := companies.FindByID(ctx, companyID)
	if err != nil {
		return nil, mapCompanyDomainError(err)
	}
	return c, nil
}

func mapCompanyDomainError(err error) error {
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae
	}
	var de *domainerr.DomainError
	if !errors.As(err, &de) {
		return apperror.Internal(string(apperror.CodeInternal), err)
	}
	switch de.Code {
	case constant.CodeCompanyNotFound, constant.CodeBranchNotFound, constant.CodeMemberNotFound, constant.CodeInvitationNotFound,
		solutionconstant.CodeSolutionNotFound:
		return apperror.NotFound(string(de.Code))
	case constant.CodeCompanyNotSelected:
		return apperror.Forbidden(apperror.MsgCompanyNotSelected)
	case constant.CodeCompanyAccessDenied, constant.CodeCompanyNotActive, constant.CodeCompanyStatusForbidden, authzconstant.CodeAdminPermissionDenied,
		constant.CodeMemberSelfForbidden, userconstant.CodeResetTargetProtected:
		return apperror.Forbidden(string(de.Code))
	case entconstant.CodeBranchLimitReached:
		return apperror.BranchLimitReached(err)
	case constant.CodeSolutionBranchesNotLimited:
		return apperror.Conflict(string(de.Code), err)
	case authzconstant.CodeLastCompanyAdmin, constant.CodeCompanySlugDuplicate, constant.CodeMemberAlreadyExists, constant.CodeBranchCodeDuplicate,
		userconstant.CodeUserEmailDuplicate, userconstant.CodeUserPhoneDuplicate, userconstant.CodeUserUsernameDuplicate:
		return apperror.Conflict(string(de.Code), err)
	case constant.CodeInvitationExpired, constant.CodeMemberTransitionInvalid, userconstant.CodeUserEmailUnverified,
		userconstant.CodeUserEmailMissing, userconstant.CodeMailDisabled, userconstant.CodeUserPasswordReused,
		constant.CodeCompanyNameInvalid, constant.CodeCompanySlugInvalid, constant.CodeCompanyStatusInvalid,
		constant.CodeMemberStatusInvalid, constant.CodeMemberUserNotFound, constant.CodeMemberIdentityRequired,
		constant.CodeBranchInactive, constant.CodeBranchNotActiveForSolution,
		constant.CodeTimezoneInvalid, constant.CodeOrgCodeInvalid, constant.CodeOrgNameInvalid, constant.CodeOrgStatusInvalid,
		userconstant.CodeUserPhoneInvalid, userconstant.CodeUserUsernameInvalid, userconstant.CodeUserIdentifierRequired,
		userconstant.CodeUserEmailInvalid, userconstant.CodeUserNameInvalid, userconstant.CodeUserPasswordInvalid:
		return apperror.Unprocessable(string(de.Code), nil, err)
	default:
		return apperror.Internal(string(de.Code), err)
	}
}

func isDomainCode(err error, code domainerr.Code) bool {
	var de *domainerr.DomainError
	return errors.As(err, &de) && de.Code == code
}

func accessorOf(p *principal.Principal) service.Accessor {
	a := service.Accessor{UserID: p.UserID, ActiveCompanyID: p.CompanyID, IsPlatformAdmin: p.IsUser() && p.IsPlatformAdmin}
	if p.IsService() {
		a.ServiceSolutionID = p.SolutionID
	}
	return a
}

func toCompanyResponse(c *entity.Company) dto.CompanyResponse {
	return dto.CompanyResponse{
		Timezone: c.Timezone,
		ID:       c.ID, Name: c.Name, Slug: c.Slug.Value(), Status: c.Status.String(),
		CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	}
}

func toBranchResponse(b *entity.Branch) dto.BranchResponse {
	return dto.BranchResponse{
		Timezone: b.Timezone,
		ID:       b.ID, CompanyID: b.CompanyID, Name: b.Name, Code: b.Code.Value(), Status: b.Status.String(),
		CreatedAt: b.CreatedAt, UpdatedAt: b.UpdatedAt,
	}
}
