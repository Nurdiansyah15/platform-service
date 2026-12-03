package authz

import (
	"errors"

	"platform-service/internal/app/apperror"
	"platform-service/internal/app/principal"
	"platform-service/internal/domain/authz/constant"
	entconstant "platform-service/internal/domain/entitlement/constant"
	domainerr "platform-service/internal/domain/errors"
	orgconstant "platform-service/internal/domain/organization/constant"
	orgservice "platform-service/internal/domain/organization/service"
	solutionconstant "platform-service/internal/domain/solution/constant"
	subconstant "platform-service/internal/domain/subscription/constant"
)

func mapAuthzDomainError(err error) error {
	// Error dari dalam Transactor.WithTx bisa sudah dipetakan.
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae
	}
	var de *domainerr.DomainError
	if !errors.As(err, &de) {
		return apperror.Internal(string(apperror.CodeInternal), err)
	}
	switch de.Code {
	case subconstant.CodeSubscriptionRequired:
		return apperror.SubscriptionRequired()
	case orgconstant.CodeCompanyNotFound, constant.CodeAssignmentNotFound, solutionconstant.CodeSolutionNotFound:
		return apperror.NotFound(string(de.Code))
	case orgconstant.CodeCompanyNotSelected:
		return apperror.Forbidden(apperror.MsgCompanyNotSelected)
	case orgconstant.CodeCompanyAccessDenied, orgconstant.CodeCompanyNotActive, constant.CodeAdminPermissionDenied, constant.CodeGrantNotHeld:
		return apperror.Forbidden(string(de.Code))
	case entconstant.CodeSeatLimitReached:
		return apperror.SeatLimitReached(err)
	case constant.CodeAssignmentDuplicate, constant.CodeLastCompanyAdmin:
		return apperror.Conflict(string(de.Code), err)
	case constant.CodeAssignmentNotMember, constant.CodeAssignmentRoleUnavailable, constant.CodeScopeTypeInvalid,
		constant.CodeAssignmentScopeMissing, constant.CodeAssignmentScopeUnexpected,
		constant.CodeScopeInvalid, constant.CodeCheckTargetRequired, constant.CodeCheckSolutionUnavailable,
		constant.CodeSolutionRequired, orgconstant.CodeBranchNotActiveForSolution:
		return apperror.Unprocessable(string(de.Code), nil, err)
	default:
		return apperror.Internal(string(de.Code), err)
	}
}

func isDomainCode(err error, code domainerr.Code) bool {
	var de *domainerr.DomainError
	return errors.As(err, &de) && de.Code == code
}

func accessorOf(p *principal.Principal) orgservice.Accessor {
	a := orgservice.Accessor{UserID: p.UserID, ActiveCompanyID: p.CompanyID, IsPlatformAdmin: p.IsUser() && p.IsPlatformAdmin}
	if p.IsService() {
		a.ServiceSolutionID = p.SolutionID
	}
	return a
}
