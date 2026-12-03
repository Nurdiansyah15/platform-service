package auth

import (
	"context"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/principal"
	"platform-service/internal/domain/authsession/constant"
	sessionservice "platform-service/internal/domain/authsession/service"
	domainerr "platform-service/internal/domain/errors"
)

// branchSelection menyusun aturan pemilihan cabang aktif user di company untuk solution sesi.
func (uc *AuthUseCase) branchSelection(ctx context.Context, userID, companyID, solutionID string, platformAdmin bool) (sessionservice.BranchSelection, error) {
	sel, _, err := uc.branchOptions(ctx, userID, companyID, solutionID, platformAdmin)
	return sel, err
}

func (uc *AuthUseCase) branchOptions(ctx context.Context, userID, companyID, solutionID string, platformAdmin bool) (sessionservice.BranchSelection, map[string]dto.SessionBranchResponse, error) {
	sel := sessionservice.BranchSelection{PlatformAdmin: platformAdmin}
	active, err := uc.deps.Branches.ActiveBranches(ctx, companyID, solutionID)
	if err != nil {
		return sel, nil, err
	}
	byID := make(map[string]dto.SessionBranchResponse, len(active))
	for _, b := range active {
		sel.Active = append(sel.Active, b.ID)
		byID[b.ID] = dto.SessionBranchResponse{ID: b.ID, Code: b.Code, Name: b.Name}
	}
	if !platformAdmin {
		if sel.Grants, err = uc.deps.Branches.BranchGrants(ctx, companyID, userID, solutionID, uc.deps.ConsoleSolutionCode); err != nil {
			return sel, nil, err
		}
	}
	return sel, byID, nil
}

// Branches menampilkan cabang yang boleh dipilih sebagai cabang aktif sesi pada company aktif.
// all_branches = boleh memilih cabang mana pun (hak level company). Kosong bila belum ada company.
//
// Required — auth: user | scope: -
func (uc *AuthUseCase) Branches(ctx context.Context, actor *principal.Principal) (*dto.SessionBranchesResponse, error) {
	out := &dto.SessionBranchesResponse{Branches: []dto.SessionBranchResponse{}}
	if actor.CompanyID == "" {
		return out, nil
	}
	session, err := uc.deps.Sessions.FindByID(ctx, actor.SessionID)
	if err != nil {
		return nil, mapAuthDomainError(err)
	}
	sel, byID, err := uc.branchOptions(ctx, actor.UserID, actor.CompanyID, session.SolutionID, actor.IsPlatformAdmin)
	if err != nil {
		return nil, mapAuthDomainError(err)
	}
	out.AllBranches = sel.All()
	out.ActiveBranchID = session.BranchID
	for _, id := range sel.Selectable() {
		out.Branches = append(out.Branches, byID[id])
	}
	return out, nil
}

// SwitchBranch mengganti cabang aktif sesi (claim bid) pada company aktif; branch_id null =
// seluruh company. Memilih cabang mengunci sesi ke cabang itu. Menerbitkan pasangan token baru
// di sesi yang sama (refresh token di-rotate), seperti switch-company.
//
// Required — auth: user (company aktif) | scope: -
func (uc *AuthUseCase) SwitchBranch(ctx context.Context, actor *principal.Principal, req dto.SwitchBranchRequest) (*dto.AuthTokenResponse, error) {
	session, err := uc.deps.Sessions.FindByID(ctx, actor.SessionID)
	if err != nil {
		return nil, mapAuthDomainError(err)
	}
	if session.CompanyID == nil {
		return nil, mapAuthDomainError(domainerr.New(constant.CodeCompanyNotSelectedForBranch))
	}
	sol, err := uc.deps.Solutions.FindByID(ctx, session.SolutionID)
	if err != nil {
		return nil, mapAuthDomainError(err)
	}
	sel, err := uc.branchSelection(ctx, actor.UserID, *session.CompanyID, sol.ID, actor.IsPlatformAdmin)
	if err != nil {
		return nil, mapAuthDomainError(err)
	}
	if !sel.Allows(req.BranchID) {
		return nil, mapAuthDomainError(domainerr.New(constant.CodeBranchNotSelectable))
	}

	refreshToken, refreshHash, err := newRefreshToken()
	if err != nil {
		return nil, mapAuthDomainError(err)
	}
	previousCompanyID := session.CompanyID
	previousHash, err := session.SwitchBranch(req.BranchID, refreshHash, uc.deps.RefreshTokenTTL, uc.now())
	if err != nil {
		return nil, mapAuthDomainError(err)
	}
	if err := uc.deps.Sessions.SaveRotation(ctx, session, previousHash, previousCompanyID); err != nil {
		if isDomainCode(err, constant.CodeSessionRotationConflict) {
			return nil, mapAuthDomainError(domainerr.New(constant.CodeSessionInvalid))
		}
		return nil, mapAuthDomainError(err)
	}
	return uc.issueTokens(ctx, session, sol.Code.Value(), refreshToken)
}
