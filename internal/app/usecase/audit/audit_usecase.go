package audit

import (
	"context"
	"errors"

	"platform-service/internal/app/apperror"
	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	"platform-service/internal/app/principal"
	authzconstant "platform-service/internal/domain/authz/constant"
	authzservice "platform-service/internal/domain/authz/service"
	domainerr "platform-service/internal/domain/errors"
	orgconstant "platform-service/internal/domain/organization/constant"
	orgrepo "platform-service/internal/domain/organization/repository"
	orgservice "platform-service/internal/domain/organization/service"
)

type AuditDeps struct {
	Query     port.AuditLogQueryReadModel
	Companies orgrepo.CompanyRepository
	Access    *orgservice.AccessPolicy
	Admin     *authzservice.CompanyAdminPolicy
}

type AuditUseCase struct{ deps AuditDeps }

func NewAuditUseCase(deps AuditDeps) *AuditUseCase { return &AuditUseCase{deps: deps} }

// ListCompany menampilkan jejak audit company. Kegagalan login dan aksi tingkat akun tidak termasuk,
// karena tidak terikat pada satu company.
//
// Required — auth: user (platform admin, atau member dengan permission audit.read) | scope: -
func (uc *AuditUseCase) ListCompany(ctx context.Context, actor *principal.Principal, companyID string, req dto.ListAuditLogQuery) ([]dto.AuditLogResponse, dto.Meta, error) {
	a := orgservice.Accessor{UserID: actor.UserID, ActiveCompanyID: actor.CompanyID, IsPlatformAdmin: actor.IsUser() && actor.IsPlatformAdmin}
	if err := uc.deps.Access.EnsureCanAccess(ctx, a, companyID); err != nil {
		return nil, dto.Meta{}, mapAuditDomainError(err)
	}
	if _, err := uc.deps.Companies.FindByID(ctx, companyID); err != nil {
		return nil, dto.Meta{}, mapAuditDomainError(err)
	}
	if err := uc.deps.Admin.EnsurePermission(ctx, a, companyID, authzconstant.PermAuditRead, authzservice.CompanyScope(companyID)); err != nil {
		return nil, dto.Meta{}, mapAuditDomainError(err)
	}
	q := readQuery(req)
	q.CompanyID, q.MaskAdmin = &companyID, !a.IsPlatformAdmin
	return uc.list(ctx, q)
}

// ListAll menampilkan jejak audit seluruh platform.
//
// Required — auth: user (platform admin) | scope: -
func (uc *AuditUseCase) ListAll(ctx context.Context, req dto.ListAdminAuditLogQuery) ([]dto.AuditLogResponse, dto.Meta, error) {
	q := readQuery(req.ListAuditLogQuery)
	q.CompanyID = req.CompanyID
	return uc.list(ctx, q)
}

func (uc *AuditUseCase) list(ctx context.Context, q port.AuditLogReadQuery) ([]dto.AuditLogResponse, dto.Meta, error) {
	items, meta, err := uc.deps.Query.List(ctx, q)
	if err != nil {
		return nil, dto.Meta{}, mapAuditDomainError(err)
	}
	return items, meta, nil
}

func readQuery(r dto.ListAuditLogQuery) port.AuditLogReadQuery {
	return port.AuditLogReadQuery{
		PaginationParams: r.PaginationParams, SolutionID: r.SolutionID, ActorType: r.ActorType, ActorID: r.ActorID,
		Action: r.Action, TargetType: r.TargetType, TargetID: r.TargetID, From: r.From, To: r.To,
	}
}

func mapAuditDomainError(err error) error {
	var de *domainerr.DomainError
	if !errors.As(err, &de) {
		return apperror.Internal(string(apperror.CodeInternal), err)
	}
	switch de.Code {
	case orgconstant.CodeCompanyNotFound:
		return apperror.NotFound(string(de.Code))
	case orgconstant.CodeCompanyNotSelected:
		return apperror.Forbidden(apperror.MsgCompanyNotSelected)
	case orgconstant.CodeCompanyAccessDenied, orgconstant.CodeCompanyNotActive, authzconstant.CodeAdminPermissionDenied:
		return apperror.Forbidden(string(de.Code))
	default:
		return apperror.Internal(string(de.Code), err)
	}
}
