package subscription

import (
	"context"
	"errors"
	"time"

	"platform-service/internal/app/apperror"
	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	auditconstant "platform-service/internal/domain/audit/constant"
	domainerr "platform-service/internal/domain/errors"
	orgvo "platform-service/internal/domain/organization/valueobject"
	solutionconstant "platform-service/internal/domain/solution/constant"
	solutionvo "platform-service/internal/domain/solution/valueobject"
	"platform-service/internal/domain/subscription/constant"
	"platform-service/internal/domain/subscription/entity"
	subrepo "platform-service/internal/domain/subscription/repository"
	subservice "platform-service/internal/domain/subscription/service"
)

// gateReportLimit membatasi jumlah company di laporan gate.
const gateReportLimit = 200

// SetAccessMode menentukan apakah company wajib berlangganan untuk memakai solution. Mewajibkan langganan
// butuh plan default aktif, dan confirm bila masih ada company yang akan kehilangan akses. Solution console
// selalu open.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *SubscriptionUseCase) SetAccessMode(ctx context.Context, solutionID string, req dto.SetAccessModeRequest) (*dto.GatePreviewResponse, error) {
	now, mode := uc.now(), solutionvo.AccessMode(req.AccessMode)
	err := uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		// Perubahan plan default ikut menunggu kunci ini.
		if err := uc.deps.Solutions.LockCatalog(ctx, solutionID); err != nil {
			return err
		}
		sol, err := uc.deps.Solutions.FindByID(ctx, solutionID)
		if err != nil || sol.AccessMode == mode {
			return err
		}
		blocked := 0
		if mode == solutionvo.AccessModeSubscription {
			if err := uc.ensureNotConsole(ctx, solutionID); err != nil {
				return err
			}
			preview, err := uc.gatePreview(ctx, solutionID, now)
			if err != nil {
				return err
			}
			if preview.DefaultPlanID == nil {
				return domainerr.New(constant.CodeGateNoDefaultPlan)
			}
			if blocked = preview.BlockedTotal; blocked > 0 && !req.Confirm {
				return domainerr.New(constant.CodeGateConfirmRequired)
			}
		}
		if err := uc.deps.Solutions.SetAccessMode(ctx, solutionID, mode); err != nil {
			return err
		}
		if mode == solutionvo.AccessModeOpen {
			if err := uc.grantLinkedRoles(ctx, solutionID, now); err != nil {
				return err
			}
		} else if err := uc.deps.Branches.FillSolution(ctx, solutionID); err != nil {
			// Solution ber-batas cabang: company yang berlangganan mendapat cabang aktif sampai batasnya.
			return err
		}
		return uc.deps.Audit.Record(ctx, port.AuditEntry{
			Action: auditconstant.ActionSolutionAccessMode, SolutionID: &solutionID, TargetType: auditconstant.TargetSolution, TargetID: solutionID,
			Metadata: map[string]any{"access_mode": req.AccessMode, "blocked_companies": blocked},
		})
	})
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	return uc.GatePreview(ctx, solutionID)
}

// grantLinkedRoles memberi role turunan company_admin yang dilewati selama gate menyala.
func (uc *SubscriptionUseCase) grantLinkedRoles(ctx context.Context, solutionID string, now time.Time) error {
	ok, err := uc.deps.CompanyAdmin.LockCompanyAdminRole(ctx)
	if err != nil || !ok {
		return err
	}
	return uc.deps.CompanyAdmin.BackfillSolution(ctx, solutionID, now)
}

// GatePreview melaporkan company yang memakai solution tetapi tidak akan punya akses bila langganan
// diwajibkan.
//
// Required — auth: user (platform admin) | scope: -
func (uc *SubscriptionUseCase) GatePreview(ctx context.Context, solutionID string) (*dto.GatePreviewResponse, error) {
	resp, err := uc.gatePreview(ctx, solutionID, uc.now())
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	return resp, nil
}

func (uc *SubscriptionUseCase) gatePreview(ctx context.Context, solutionID string, now time.Time) (*dto.GatePreviewResponse, error) {
	sol, err := uc.deps.Solutions.FindByID(ctx, solutionID)
	if err != nil {
		return nil, err
	}
	resp := &dto.GatePreviewResponse{AccessMode: string(sol.AccessMode), Blocked: []dto.GateCompanyResponse{}}
	plan, err := uc.deps.Plans.FindDefaultForShare(ctx, solutionID)
	if err != nil {
		return nil, err
	}
	if plan != nil { // plan default selalu aktif (ck_plans_default)
		resp.DefaultPlanID = &plan.ID
	}
	users, err := uc.deps.Subscriptions.SolutionUsers(ctx, solutionID, nil)
	if err != nil {
		return nil, err
	}
	resp.CompaniesTotal = len(users)
	for _, u := range users {
		if uc.deps.Lifecycle.deps.Rules.Evaluate(u.Subscription, orgvo.CompanyStatusActive, now).Mode != subservice.AccessNone {
			continue
		}
		if resp.BlockedTotal++; len(resp.Blocked) < gateReportLimit {
			resp.Blocked = append(resp.Blocked, toGateCompany(u))
		}
	}
	return resp, nil
}

// Enroll membuat langganan ke plan bagi company aktif yang sudah memakai solution tetapi belum pernah
// berlangganan. Setiap company diproses dalam transaksi sendiri, sehingga dapat diulang. Yang pernah
// berlangganan dilewati: berhentinya mungkin disengaja.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *SubscriptionUseCase) Enroll(ctx context.Context, solutionID string, req dto.EnrollRequest) (*dto.EnrollResponse, error) {
	if _, err := uc.deps.Solutions.FindByID(ctx, solutionID); err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	if err := uc.ensureNotConsole(ctx, solutionID); err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	if _, err := uc.enrollTerms(ctx, solutionID, req.PlanID); err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	users, err := uc.deps.Subscriptions.SolutionUsers(ctx, solutionID, nil)
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	resp := &dto.EnrollResponse{DryRun: req.DryRun, Companies: []dto.GateCompanyResponse{}, Failed: []dto.EnrollFailure{}}
	for _, u := range users {
		if u.EverSubscribed {
			continue
		}
		created := true
		if !req.DryRun {
			if created, err = uc.enrollOne(ctx, u.CompanyID, solutionID, req.PlanID); err != nil {
				var ae *apperror.AppError
				mapped := mapSubscriptionDomainError(err)
				if !errors.As(mapped, &ae) || ae.Code == apperror.CodeInternal {
					return nil, mapped
				}
				resp.Failed = append(resp.Failed, dto.EnrollFailure{CompanyID: u.CompanyID, CompanyName: u.Name, ErrorCode: ae.Message})
				continue
			}
		}
		if !created {
			continue
		}
		if resp.Enrolled++; len(resp.Companies) < gateReportLimit {
			resp.Companies = append(resp.Companies, toGateCompany(u))
		}
	}
	return resp, nil
}

// enrollOne — false bila company sudah berlangganan atau tidak lagi memakai solution. Trial tidak dipakai.
func (uc *SubscriptionUseCase) enrollOne(ctx context.Context, companyID, solutionID, planID string) (bool, error) {
	created := false
	err := uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		if err := uc.lockForCreate(ctx, companyID); err != nil {
			return err
		}
		users, err := uc.deps.Subscriptions.SolutionUsers(ctx, solutionID, &companyID)
		if err != nil || len(users) == 0 || users[0].EverSubscribed {
			return err
		}
		terms, err := uc.enrollTerms(ctx, solutionID, planID)
		if err != nil {
			return err
		}
		if _, err := uc.create(ctx, entity.NewSubscriptionParams{CompanyID: companyID, Plan: terms}, uc.now()); err != nil {
			return err
		}
		created = true
		return uc.deps.Audit.Record(ctx, port.AuditEntry{
			Action: auditconstant.ActionSolutionEnrolled, CompanyID: &companyID, SolutionID: &solutionID,
			TargetType: auditconstant.TargetSolution, TargetID: solutionID, Metadata: map[string]any{"plan_id": planID},
		})
	})
	return created && err == nil, err
}

func (uc *SubscriptionUseCase) enrollTerms(ctx context.Context, solutionID, planID string) (entity.PlanTerms, error) {
	plan, terms, err := uc.planTerms(ctx, planID, "")
	if err == nil && plan.SolutionID != solutionID {
		err = domainerr.New(constant.CodeSubscriptionPlanUnavailable)
	}
	return terms, err
}

func (uc *SubscriptionUseCase) ensureNotConsole(ctx context.Context, solutionID string) error {
	consoleID, err := uc.deps.Console.ConsoleSolutionID(ctx)
	if isDomainCode(err, solutionconstant.CodeSolutionNotFound) {
		return nil // seeder console belum dijalankan
	}
	if err == nil && consoleID == solutionID {
		err = domainerr.New(constant.CodeGateConsole)
	}
	return err
}

func toGateCompany(u subrepo.SolutionUser) dto.GateCompanyResponse {
	return dto.GateCompanyResponse{ID: u.CompanyID, Name: u.Name, Slug: u.Slug, RoleUsers: u.RoleUsers, Sessions: u.Sessions, EverSubscribed: u.EverSubscribed}
}
