package subscription

import (
	"context"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	"platform-service/internal/app/principal"
	auditconstant "platform-service/internal/domain/audit/constant"
	authzconstant "platform-service/internal/domain/authz/constant"
	authzservice "platform-service/internal/domain/authz/service"
	domainerr "platform-service/internal/domain/errors"
	orgconstant "platform-service/internal/domain/organization/constant"
	"platform-service/internal/domain/subscription/constant"
	"platform-service/internal/domain/subscription/entity"
)

// RequestPlan mengajukan plan publik yang tidak dapat dipilih sendiri. Maksimal satu yang menunggu per
// company per solution.
//
// Required — auth: user (platform admin / member dengan permission subscription.manage) | scope: - | deployment: cloud
func (uc *CompanySubscriptionUseCase) RequestPlan(ctx context.Context, actor *principal.Principal, companyID, solutionID string, req dto.CreatePlanRequestRequest) (*dto.PlanRequestResponse, error) {
	if err := uc.ensureManageable(ctx, actor, companyID, solutionID); err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	var r *entity.PlanRequest
	err := uc.sub.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		plan, terms, err := uc.publicPlan(ctx, solutionID, req.PlanID, req.Cycle)
		if err != nil {
			return err
		}
		if plan.SelfService {
			return domainerr.New(constant.CodePlanRequestNotNeeded)
		}
		s, err := uc.live(ctx, companyID, solutionID)
		if err != nil {
			return err
		}
		if s != nil {
			if err := s.EnsurePlanChangeable(terms); err != nil {
				return err
			}
		}
		r = entity.NewPlanRequest(companyID, terms, req.Note, actor.UserID, uc.sub.now())
		if err := uc.deps.Requests.Save(ctx, r); err != nil {
			return err
		}
		return uc.auditRequest(ctx, auditconstant.ActionPlanRequestCreated, r)
	})
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	return uc.request(ctx, r.ID)
}

// ListCompanyRequests menampilkan pengajuan company pada solution.
//
// Required — auth: user (platform admin / member dengan cid) | scope: -
func (uc *CompanySubscriptionUseCase) ListCompanyRequests(ctx context.Context, actor *principal.Principal, companyID, solutionID string, q dto.PaginationParams) ([]dto.PlanRequestResponse, dto.Meta, error) {
	if err := uc.ensureReadable(ctx, actor, companyID, solutionID); err != nil {
		return nil, dto.Meta{}, mapSubscriptionDomainError(err)
	}
	items, meta, err := uc.deps.RequestQuery.ListPlanRequests(ctx, port.PlanRequestListReadQuery{CompanyID: &companyID, SolutionID: &solutionID, PaginationParams: q})
	if err != nil {
		return nil, dto.Meta{}, mapSubscriptionDomainError(err)
	}
	return items, meta, nil
}

// CancelRequest menarik pengajuan yang masih menunggu. Milik company lain dilaporkan 404.
//
// Required — auth: user (platform admin / member dengan permission subscription.manage) | scope: - | deployment: cloud
func (uc *CompanySubscriptionUseCase) CancelRequest(ctx context.Context, actor *principal.Principal, id string) (*dto.PlanRequestResponse, error) {
	r, err := uc.deps.Requests.FindByID(ctx, id)
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	if err := uc.sub.access.EnsureCanAccess(ctx, accessorOf(actor).WithoutGate(), r.CompanyID); err != nil {
		if isDomainCode(err, orgconstant.CodeCompanyAccessDenied) {
			err = domainerr.New(constant.CodePlanRequestNotFound)
		}
		return nil, mapSubscriptionDomainError(err)
	}
	if err := uc.deps.Admin.EnsurePermission(ctx, accessorOf(actor), r.CompanyID, authzconstant.PermSubscriptionManage, authzservice.CompanyScope(r.CompanyID)); err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	return uc.decide(ctx, id, auditconstant.ActionPlanRequestCanceled, func(_ context.Context, r *entity.PlanRequest) error {
		return r.Cancel(actor.UserID, uc.sub.now())
	})
}

// ListRequests menampilkan pengajuan lintas company.
//
// Required — auth: user (platform admin) | scope: -
func (uc *CompanySubscriptionUseCase) ListRequests(ctx context.Context, q dto.ListPlanRequestQuery) ([]dto.PlanRequestResponse, dto.Meta, error) {
	items, meta, err := uc.deps.RequestQuery.ListPlanRequests(ctx, port.PlanRequestListReadQuery{
		CompanyID: q.CompanyID, SolutionID: q.SolutionID, Status: q.Status, Search: q.Search, PaginationParams: q.PaginationParams,
	})
	if err != nil {
		return nil, dto.Meta{}, mapSubscriptionDomainError(err)
	}
	return items, meta, nil
}

// ApproveRequest memasang plan yang diajukan: langganan baru, atau ganti plan pada langganan berjalan.
// Bila plan tidak dapat dipasang, pengajuan tetap menunggu.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *CompanySubscriptionUseCase) ApproveRequest(ctx context.Context, actor *principal.Principal, id string, req dto.ApprovePlanRequestRequest) (*dto.PlanRequestResponse, error) {
	return uc.decide(ctx, id, auditconstant.ActionPlanRequestApproved, func(ctx context.Context, r *entity.PlanRequest) error {
		now := uc.sub.now()
		if err := r.Approve(actor.UserID, req.Note, now); err != nil {
			return err
		}
		plan, err := uc.sub.deps.Plans.FindByIDForShare(ctx, r.PlanID)
		if err != nil {
			return domainerr.New(constant.CodeSubscriptionPlanUnavailable)
		}
		c, _ := plan.CycleByID(r.CycleID)
		// Urutan kunci company → subscription, sama dengan pembuatan.
		if err := uc.sub.lockForCreate(ctx, r.CompanyID); err != nil {
			return err
		}
		s, err := uc.live(ctx, r.CompanyID, r.SolutionID)
		if err != nil {
			return err
		}
		if s != nil {
			if s, err = uc.sub.deps.Subscriptions.FindByIDForUpdate(ctx, s.ID); err != nil {
				return err
			}
			return uc.sub.changePlan(ctx, s, dto.ChangePlanRequest{PlanID: r.PlanID, Cycle: c.Code, Effective: req.Effective, Force: req.Force}, now)
		}
		_, terms, err := uc.sub.planTerms(ctx, r.PlanID, c.Code)
		if err != nil {
			return err
		}
		_, err = uc.sub.create(ctx, entity.NewSubscriptionParams{CompanyID: r.CompanyID, Plan: terms}, now)
		return err
	})
}

// RejectRequest menolak pengajuan dengan alasan.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *CompanySubscriptionUseCase) RejectRequest(ctx context.Context, actor *principal.Principal, id string, req dto.RejectPlanRequestRequest) (*dto.PlanRequestResponse, error) {
	return uc.decide(ctx, id, auditconstant.ActionPlanRequestRejected, func(_ context.Context, r *entity.PlanRequest) error {
		return r.Reject(actor.UserID, &req.Reason, uc.sub.now())
	})
}

// decide menjalankan keputusan pada pengajuan yang terkunci.
func (uc *CompanySubscriptionUseCase) decide(ctx context.Context, id, action string, fn func(ctx context.Context, r *entity.PlanRequest) error) (*dto.PlanRequestResponse, error) {
	err := uc.sub.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		r, err := uc.deps.Requests.FindByIDForUpdate(ctx, id)
		if err != nil {
			return err
		}
		if err := fn(ctx, r); err != nil {
			return err
		}
		if err := uc.deps.Requests.Save(ctx, r); err != nil {
			return err
		}
		return uc.auditRequest(ctx, action, r)
	})
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	return uc.request(ctx, id)
}

func (uc *CompanySubscriptionUseCase) auditRequest(ctx context.Context, action string, r *entity.PlanRequest) error {
	return uc.deps.Audit.Record(ctx, port.AuditEntry{
		Action: action, CompanyID: &r.CompanyID, SolutionID: &r.SolutionID, TargetType: auditconstant.TargetPlanRequest, TargetID: r.ID,
		Metadata: map[string]any{"plan_id": r.PlanID, "status": string(r.Status), "decision_note": r.DecisionNote},
	})
}

func (uc *CompanySubscriptionUseCase) request(ctx context.Context, id string) (*dto.PlanRequestResponse, error) {
	items, _, err := uc.deps.RequestQuery.ListPlanRequests(ctx, port.PlanRequestListReadQuery{ID: &id})
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	if len(items) == 0 {
		return nil, mapSubscriptionDomainError(domainerr.New(constant.CodePlanRequestNotFound))
	}
	return &items[0], nil
}
