package authz

import (
	"context"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/principal"
	"platform-service/internal/domain/authz/entity"
	authzservice "platform-service/internal/domain/authz/service"
	"platform-service/internal/domain/authz/valueobject"
)

const (
	holdersDefaultLimit = 50
	holdersMaxLimit     = 200
)

// PermissionHolders menampilkan member active yang memegang permission pada scope tertentu,
// mis. untuk memilih penerima notifikasi. Memakai Evaluate yang sama dengan Check, sehingga
// hasilnya selalu sejalan. Bukan pengganti Check untuk keputusan akses.
//
// Required — auth: user (platform admin / member dengan cid) atau service | scope: authz:check
func (uc *AuthzUseCase) PermissionHolders(ctx context.Context, actor *principal.Principal, companyID string, req dto.PermissionHoldersQuery) ([]dto.PermissionHolderResponse, dto.Meta, error) {
	if err := uc.access.EnsureCanAccess(ctx, accessorOf(actor), companyID); err != nil {
		return nil, dto.Meta{}, mapAuthzDomainError(err)
	}
	solutionID, err := uc.targetSolution(ctx, actor, dto.SolutionFilterQuery{SolutionID: req.SolutionID})
	if err != nil {
		return nil, dto.Meta{}, mapAuthzDomainError(err)
	}
	st, err := valueobject.NewScopeType(req.ScopeType)
	if err != nil {
		return nil, dto.Meta{}, mapAuthzDomainError(err)
	}
	scope, err := uc.deps.Scopes.Resolve(ctx, authzservice.ScopeInput{
		SolutionID: solutionID, CompanyID: companyID, Type: st, ID: req.ScopeID, ParentID: req.ParentID,
	})
	if err != nil {
		return nil, dto.Meta{}, mapAuthzDomainError(err)
	}
	// GATE-SUBSCRIPTION (nonaktif sementara): kosong bila company tidak subscribe (= effectiveGrants).
	// usable, err := uc.deps.Subscriptions.HasUsable(ctx, companyID, solutionID)
	// if err != nil {
	// 	return nil, dto.Meta{}, mapAuthzDomainError(err)
	// }
	// if !usable {
	// 	return []dto.PermissionHolderResponse{}, dto.NewMeta(1, holdersDefaultLimit, 0), nil
	// }

	// Urut user (nama, ID), sehingga grant satu user selalu berurutan.
	rows, err := uc.deps.Holders.PermissionGrants(ctx, companyID, solutionID, req.Permission)
	if err != nil {
		return nil, dto.Meta{}, mapAuthzDomainError(err)
	}

	var holders []dto.PermissionHolderResponse
	for start := 0; start < len(rows); {
		end := start
		var grants []entity.Grant
		for end < len(rows) && rows[end].UserID == rows[start].UserID {
			grants = append(grants, rows[end].Grant)
			end++
		}
		if ok, roles := authzservice.Evaluate(grants, req.Permission, scope); ok {
			holders = append(holders, dto.PermissionHolderResponse{
				UserID: rows[start].UserID, Name: rows[start].UserName, GrantedBy: roles,
			})
		}
		start = end
	}

	page, limit := 1, holdersDefaultLimit
	if req.Page != nil && *req.Page > 0 {
		page = *req.Page
	}
	if req.Limit != nil && *req.Limit > 0 {
		limit = min(*req.Limit, holdersMaxLimit)
	}
	// Dibatasi lebih dulu agar page yang sangat besar tidak overflow.
	from := min(min(page-1, len(holders))*limit, len(holders))
	out := append([]dto.PermissionHolderResponse{}, holders[from:min(from+limit, len(holders))]...)
	return out, dto.NewMeta(int64(page), limit, int64(len(holders))), nil
}
