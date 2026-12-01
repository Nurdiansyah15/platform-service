package subscription

import (
	"context"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	"platform-service/internal/app/principal"
	authzconstant "platform-service/internal/domain/authz/constant"
	authzservice "platform-service/internal/domain/authz/service"
	domainerr "platform-service/internal/domain/errors"
	planentity "platform-service/internal/domain/plan/entity"
	solutionconstant "platform-service/internal/domain/solution/constant"
	"platform-service/internal/domain/subscription/constant"
	"platform-service/internal/domain/subscription/entity"
	subrepo "platform-service/internal/domain/subscription/repository"
	"platform-service/internal/domain/subscription/valueobject"
)

type CompanySubscriptionDeps struct {
	Subscriptions *SubscriptionUseCase
	Admin         *authzservice.CompanyAdminPolicy
	Requests      subrepo.PlanRequestRepository
	RequestQuery  port.PlanRequestQueryReadModel
	PlanQuery     port.PlanQueryReadModel
	Audit         port.AuditLog
}

// CompanySubscriptionUseCase adalah langganan dari sisi company: hanya plan publik yang self-service, tanpa
// force, dan pembatalan hanya di akhir periode.
type CompanySubscriptionUseCase struct {
	deps CompanySubscriptionDeps
	sub  *SubscriptionUseCase
}

func NewCompanySubscriptionUseCase(deps CompanySubscriptionDeps) *CompanySubscriptionUseCase {
	return &CompanySubscriptionUseCase{deps: deps, sub: deps.Subscriptions}
}

// Get menampilkan keadaan langganan company pada solution.
//
// Required — auth: user (platform admin / member dengan cid) atau service solution itu | scope: entitlements:read
func (uc *CompanySubscriptionUseCase) Get(ctx context.Context, actor *principal.Principal, companyID, solutionID string) (*dto.CompanySubscriptionResponse, error) {
	if err := uc.ensureReadable(ctx, actor, companyID, solutionID); err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	out := &dto.CompanySubscriptionResponse{}
	s, err := uc.live(ctx, companyID, solutionID)
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	if s != nil {
		item, err := uc.sub.deps.Query.GetSubscription(ctx, s.ID)
		if err != nil {
			return nil, mapSubscriptionDomainError(err)
		}
		resp := toSubscriptionResponse(*item, isPlatformAdmin(actor))
		out.Subscription = &resp
	}
	used, err := uc.sub.deps.Trials.Used(ctx, companyID, solutionID)
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	out.TrialAvailable = !used
	pending := string(entity.PlanRequestPending)
	requests, _, err := uc.deps.RequestQuery.ListPlanRequests(ctx, port.PlanRequestListReadQuery{CompanyID: &companyID, SolutionID: &solutionID, Status: &pending})
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	if len(requests) > 0 {
		out.PendingRequest = &requests[0]
	}
	return out, nil
}

// ListPlans menampilkan plan publik beserta cara company mendapatkannya.
//
// Required — auth: user (platform admin / member dengan cid) | scope: -
func (uc *CompanySubscriptionUseCase) ListPlans(ctx context.Context, actor *principal.Principal, companyID, solutionID string) ([]dto.CompanyPlanResponse, error) {
	if err := uc.ensureReadable(ctx, actor, companyID, solutionID); err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	s, err := uc.live(ctx, companyID, solutionID)
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	trialUsed, err := uc.sub.deps.Trials.Used(ctx, companyID, solutionID)
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	active, limit := true, 100
	plans, _, err := uc.deps.PlanQuery.ListPlans(ctx, port.PlanListReadQuery{
		SolutionID: solutionID, IsActive: &active, PublicOnly: true, ActiveCyclesOnly: true, PaginationParams: dto.PaginationParams{Limit: &limit},
	})
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	out := make([]dto.CompanyPlanResponse, 0, len(plans))
	for _, p := range plans {
		it := dto.CompanyPlanResponse{PlanResponse: p, Exceeds: []dto.UsageExceedsItem{}, Action: dto.PlanActionRequest}
		benefits, err := uc.deps.PlanQuery.ListPlanBenefits(ctx, p.ID)
		if err != nil {
			return nil, mapSubscriptionDomainError(err)
		}
		it.Benefits = make([]dto.AssignedBenefitResponse, 0, len(benefits))
		for _, b := range benefits {
			it.Benefits = append(it.Benefits, dto.AssignedBenefitResponse{
				BenefitID: b.BenefitID, Code: b.Code, Name: b.Name, ValueType: b.ValueType,
				AggregationStrategy: b.AggregationStrategy, Unit: b.Unit, Metering: b.Metering, Value: b.Value,
			})
		}
		if p.SelfService && s == nil {
			it.Action = dto.PlanActionSubscribe
			it.TrialAvailable = p.TrialDays > 0 && !trialUsed
		}
		if s != nil {
			if err := uc.describeChange(ctx, s, p, &it); err != nil {
				return nil, mapSubscriptionDomainError(err)
			}
		}
		out = append(out, it)
	}
	return out, nil
}

// describeChange mengisi akibat pindah dari subscription berjalan ke plan p.
func (uc *CompanySubscriptionUseCase) describeChange(ctx context.Context, s *entity.Subscription, p dto.PlanResponse, it *dto.CompanyPlanResponse) error {
	if p.ID == s.PlanID {
		it.Action = dto.PlanActionCurrent
		return nil
	}
	now := uc.sub.now()
	reductions, err := uc.sub.planReductions(ctx, s, p.ID, now)
	if err != nil {
		return err
	}
	schedule := len(reductions) > 0 && s.Status == valueobject.StatusActive
	exceeds, err := uc.sub.usageExceeds(ctx, s, reductions, schedule, now)
	if err != nil {
		return err
	}
	if len(exceeds) > 0 {
		it.Exceeds = exceeds
	}
	if !p.SelfService {
		return nil
	}
	if len(exceeds) > 0 {
		it.Action = dto.PlanActionUnavailable
		return nil
	}
	effective := dto.EffectiveNow
	if schedule {
		effective = dto.EffectivePeriodEnd
	}
	it.Action, it.Effective = dto.PlanActionChange, &effective
	return nil
}

// Subscribe berlangganan plan self-service. Trial dimulai bila plan menyediakannya dan company belum
// pernah memakainya. Mengulang dengan plan yang sama mengembalikan langganan yang ada (created=false).
//
// Required — auth: user (platform admin / member dengan permission subscription.manage) | scope: - | deployment: cloud
func (uc *CompanySubscriptionUseCase) Subscribe(ctx context.Context, actor *principal.Principal, companyID, solutionID string, req dto.SubscribeRequest) (*dto.SubscriptionResponse, bool, error) {
	if err := uc.ensureManageable(ctx, actor, companyID, solutionID); err != nil {
		return nil, false, mapSubscriptionDomainError(err)
	}
	now := uc.sub.now()
	created := false
	var s *entity.Subscription
	err := uc.sub.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		if err := uc.sub.lockForCreate(ctx, companyID); err != nil {
			return err
		}
		plan, terms, err := uc.selectable(ctx, solutionID, req.PlanID, req.Cycle)
		if err != nil {
			return err
		}
		if s, err = uc.live(ctx, companyID, solutionID); err != nil {
			return err
		}
		if s != nil {
			if s.PlanID != plan.ID || (req.Cycle != "" && s.CycleID != terms.CycleID) {
				return domainerr.New(constant.CodeSubscriptionAlreadyLive)
			}
			return nil
		}
		used, err := uc.sub.deps.Trials.Used(ctx, companyID, solutionID)
		if err != nil {
			return err
		}
		p := entity.NewSubscriptionParams{CompanyID: companyID, Plan: terms}
		if plan.TrialDays > 0 && !used {
			p.Status, p.TrialDays, p.ConvertAfterTrial = string(valueobject.StatusTrialing), plan.TrialDays, true
		}
		created = true
		s, err = uc.sub.create(ctx, p, now)
		return err
	})
	if err != nil {
		return nil, false, mapSubscriptionDomainError(err)
	}
	resp, err := uc.response(ctx, actor, s.ID)
	return resp, created, err
}

// ChangePlan mengganti plan langganan berjalan ke plan self-service.
//
// Required — auth: user (platform admin / member dengan permission subscription.manage) | scope: - | deployment: cloud
func (uc *CompanySubscriptionUseCase) ChangePlan(ctx context.Context, actor *principal.Principal, companyID, solutionID string, req dto.CompanyChangePlanRequest) (*dto.SubscriptionResponse, error) {
	return uc.withLive(ctx, actor, companyID, solutionID, func(ctx context.Context, s *entity.Subscription) error {
		if _, _, err := uc.selectable(ctx, solutionID, req.PlanID, req.Cycle); err != nil {
			return err
		}
		return uc.sub.changePlan(ctx, s, dto.ChangePlanRequest{PlanID: req.PlanID, Cycle: req.Cycle, Effective: req.Effective}, uc.sub.now())
	})
}

// Cancel membatalkan langganan di akhir periode (atau trial).
//
// Required — auth: user (platform admin / member dengan permission subscription.manage) | scope: - | deployment: cloud
func (uc *CompanySubscriptionUseCase) Cancel(ctx context.Context, actor *principal.Principal, companyID, solutionID string) (*dto.SubscriptionResponse, error) {
	return uc.withLive(ctx, actor, companyID, solutionID, func(ctx context.Context, s *entity.Subscription) error {
		if err := s.CancelAtEnd(uc.sub.now()); err != nil {
			return err
		}
		return uc.sub.saveUpdated(ctx, s)
	})
}

// Resume mencabut pembatalan yang dijadwalkan. Langganan past_due hanya dilanjutkan platform admin.
//
// Required — auth: user (platform admin / member dengan permission subscription.manage) | scope: - | deployment: cloud
func (uc *CompanySubscriptionUseCase) Resume(ctx context.Context, actor *principal.Principal, companyID, solutionID string) (*dto.SubscriptionResponse, error) {
	return uc.withLive(ctx, actor, companyID, solutionID, func(ctx context.Context, s *entity.Subscription) error {
		if !s.CancelAtPeriodEnd {
			return domainerr.New(constant.CodeSubscriptionNotReactivatable)
		}
		if _, err := s.Reactivate(0, uc.sub.now()); err != nil {
			return err
		}
		return uc.sub.saveUpdated(ctx, s)
	})
}

// CancelScheduledChange membatalkan perubahan plan terjadwal.
//
// Required — auth: user (platform admin / member dengan permission subscription.manage) | scope: - | deployment: cloud
func (uc *CompanySubscriptionUseCase) CancelScheduledChange(ctx context.Context, actor *principal.Principal, companyID, solutionID string) (*dto.SubscriptionResponse, error) {
	return uc.withLive(ctx, actor, companyID, solutionID, func(ctx context.Context, s *entity.Subscription) error {
		if err := s.CancelScheduledChange(uc.sub.now()); err != nil {
			return err
		}
		return uc.sub.saveUpdated(ctx, s)
	})
}

// withLive menjalankan fn pada langganan berjalan company yang sudah dikunci.
func (uc *CompanySubscriptionUseCase) withLive(ctx context.Context, actor *principal.Principal, companyID, solutionID string, fn func(ctx context.Context, s *entity.Subscription) error) (*dto.SubscriptionResponse, error) {
	if err := uc.ensureManageable(ctx, actor, companyID, solutionID); err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	s, err := uc.sub.deps.Subscriptions.FindLive(ctx, companyID, solutionID)
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	if err := uc.sub.withSubscription(ctx, s.ID, fn); err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	return uc.response(ctx, actor, s.ID)
}

// live — langganan berjalan; nil bila tidak ada.
func (uc *CompanySubscriptionUseCase) live(ctx context.Context, companyID, solutionID string) (*entity.Subscription, error) {
	s, err := uc.sub.deps.Subscriptions.FindLive(ctx, companyID, solutionID)
	if isDomainCode(err, constant.CodeSubscriptionNotFound) {
		return nil, nil
	}
	return s, err
}

// selectable memuat plan yang boleh dipilih company sendiri, ditahan sampai transaksi selesai.
func (uc *CompanySubscriptionUseCase) selectable(ctx context.Context, solutionID, planID, cycle string) (*planentity.Plan, entity.PlanTerms, error) {
	plan, terms, err := uc.publicPlan(ctx, solutionID, planID, cycle)
	if err != nil {
		return nil, entity.PlanTerms{}, err
	}
	if !plan.SelfService {
		return nil, entity.PlanTerms{}, domainerr.New(constant.CodeSubscriptionPlanNotSelectable)
	}
	return plan, terms, nil
}

// publicPlan — plan tidak publik atau milik solution lain dilaporkan sama dengan plan yang tidak ada.
func (uc *CompanySubscriptionUseCase) publicPlan(ctx context.Context, solutionID, planID, cycle string) (*planentity.Plan, entity.PlanTerms, error) {
	plan, terms, err := uc.sub.planTerms(ctx, planID, cycle)
	if err != nil {
		return nil, entity.PlanTerms{}, err
	}
	if !plan.IsPublic || plan.SolutionID != solutionID {
		return nil, entity.PlanTerms{}, domainerr.New(constant.CodeSubscriptionPlanUnavailable)
	}
	return plan, terms, nil
}

func (uc *CompanySubscriptionUseCase) ensureReadable(ctx context.Context, actor *principal.Principal, companyID, solutionID string) error {
	if err := uc.sub.access.EnsureCanAccess(ctx, accessorOf(actor).WithoutGate(), companyID); err != nil {
		return err
	}
	if _, err := uc.sub.deps.Companies.FindByID(ctx, companyID); err != nil {
		return err
	}
	sol, err := uc.sub.deps.Solutions.FindByID(ctx, solutionID)
	if err != nil {
		return err
	}
	if (actor.IsService() && actor.SolutionID != solutionID) || (!sol.IsActive() && !isPlatformAdmin(actor)) {
		return domainerr.New(solutionconstant.CodeSolutionNotFound)
	}
	return nil
}

func (uc *CompanySubscriptionUseCase) ensureManageable(ctx context.Context, actor *principal.Principal, companyID, solutionID string) error {
	if err := uc.ensureReadable(ctx, actor, companyID, solutionID); err != nil {
		return err
	}
	return uc.deps.Admin.EnsurePermission(ctx, accessorOf(actor), companyID, authzconstant.PermSubscriptionManage, authzservice.CompanyScope(companyID))
}

func (uc *CompanySubscriptionUseCase) response(ctx context.Context, actor *principal.Principal, id string) (*dto.SubscriptionResponse, error) {
	item, err := uc.sub.deps.Query.GetSubscription(ctx, id)
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	resp := toSubscriptionResponse(*item, isPlatformAdmin(actor))
	return &resp, nil
}
