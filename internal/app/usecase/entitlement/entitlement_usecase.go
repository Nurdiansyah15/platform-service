package entitlement

import (
	"context"
	"math/big"
	"time"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/principal"
	benefitconstant "platform-service/internal/domain/benefit/constant"
	benefitrepo "platform-service/internal/domain/benefit/repository"
	"platform-service/internal/domain/entitlement/constant"
	ententity "platform-service/internal/domain/entitlement/entity"
	entservice "platform-service/internal/domain/entitlement/service"
	domainerr "platform-service/internal/domain/errors"
	orgconstant "platform-service/internal/domain/organization/constant"
	orgrepo "platform-service/internal/domain/organization/repository"
	orgservice "platform-service/internal/domain/organization/service"
	solutionconstant "platform-service/internal/domain/solution/constant"
	solutionrepo "platform-service/internal/domain/solution/repository"
	subservice "platform-service/internal/domain/subscription/service"
	usageservice "platform-service/internal/domain/usage/service"
)

type EntitlementDeps struct {
	Benefits  benefitrepo.BenefitRepository
	Solutions solutionrepo.SolutionRepository
	Companies orgrepo.CompanyRepository
	Members   orgrepo.CompanyMemberRepository
	// Gate menentukan apakah company boleh memakai solution (langganan).
	Gate      *subservice.Gate
	Evaluator *Evaluator
	Usage     *usageservice.CurrentUsage
}

type EntitlementUseCase struct {
	deps   EntitlementDeps
	access *orgservice.AccessPolicy
	now    func() time.Time
}

func NewEntitlementUseCase(deps EntitlementDeps) *EntitlementUseCase {
	return &EntitlementUseCase{deps: deps, access: orgservice.NewAccessPolicy(deps.Members, deps.Companies, deps.Gate), now: time.Now}
}

// List menghitung entitlement company atas seluruh benefit solution dari snapshot
// subscription (spec §3.10), lengkap dengan limit / used / remaining untuk benefit di-meter.
//
// Required — auth: user (platform admin / member dengan tid) atau service | scope: entitlements:read
func (uc *EntitlementUseCase) List(ctx context.Context, actor *principal.Principal, companyID, solutionID string) (*dto.EntitlementsResponse, error) {
	if err := uc.authorize(ctx, actor, companyID, solutionID); err != nil {
		return nil, err
	}
	return uc.evaluate(ctx, companyID, solutionID, "")
}

// Get menghitung entitlement satu benefit.
//
// Required — auth: user (platform admin / member dengan tid) atau service | scope: entitlements:read
func (uc *EntitlementUseCase) Get(ctx context.Context, actor *principal.Principal, companyID, solutionID, benefitCode string) (*dto.EntitlementResponse, error) {
	if err := uc.authorize(ctx, actor, companyID, solutionID); err != nil {
		return nil, err
	}
	if _, err := uc.deps.Benefits.FindByCode(ctx, solutionID, benefitCode); err != nil {
		return nil, mapEntitlementDomainError(err)
	}
	resp, err := uc.evaluate(ctx, companyID, solutionID, benefitCode)
	if err != nil {
		return nil, err
	}
	return &resp.Entitlements[0], nil
}

// authorize: token service hanya untuk solution miliknya; company & solution harus ada;
// akses company mengikuti AccessPolicy.
func (uc *EntitlementUseCase) authorize(ctx context.Context, actor *principal.Principal, companyID, solutionID string) error {
	if actor.IsService() && actor.SolutionID != solutionID {
		return mapEntitlementDomainError(domainerr.New(orgconstant.CodeCompanyAccessDenied))
	}
	if err := uc.access.EnsureCanAccess(ctx, accessorOf(actor).WithoutGate(), companyID); err != nil {
		return mapEntitlementDomainError(err)
	}
	if _, err := uc.deps.Companies.FindByID(ctx, companyID); err != nil {
		return mapEntitlementDomainError(err)
	}
	sol, err := uc.deps.Solutions.FindByID(ctx, solutionID)
	if err != nil {
		return mapEntitlementDomainError(err)
	}
	if !sol.IsActive() && !isPlatformAdmin(actor) {
		return mapEntitlementDomainError(domainerr.New(solutionconstant.CodeSolutionNotFound))
	}
	return nil
}

// evaluate menyusun respons; code terisi = hanya benefit itu.
func (uc *EntitlementUseCase) evaluate(ctx context.Context, companyID, solutionID, code string) (*dto.EntitlementsResponse, error) {
	now := uc.now()
	e, err := uc.deps.Evaluator.evaluate(ctx, companyID, solutionID, now)
	if err != nil {
		return nil, mapEntitlementDomainError(err)
	}
	src := e.source
	resp := &dto.EntitlementsResponse{
		CompanyID: companyID, SolutionID: solutionID, AccessMode: string(src.Access.Mode), GraceEndsAt: src.Access.GraceEndsAt,
		NextChangeAt: src.NextChangeAt(), Revision: e.revision, Entitlements: make([]dto.EntitlementResponse, 0, len(e.items)),
	}
	if s := src.Subscription; s != nil {
		resp.Subscription = &dto.EntitlementSubscription{ID: s.ID, Status: s.Status.String(), PlanID: s.PlanID, CurrentPeriodEnd: s.CurrentPeriodEnd}
		if s.IsTrialing() {
			resp.TrialEndsAt = s.TrialEndsAt
		}
	}
	start, end := src.Period()
	for _, ent := range e.items {
		b := ent.Benefit
		if code != "" && b.Code.Value() != code {
			continue
		}
		item := toEntitlementResponse(ent)
		_, item.Overridden = src.Overrides[b.ID]
		if b.IsMetered() && ent.Granted {
			used, period, err := uc.deps.Usage.Used(ctx, b, companyID, start, end, now)
			if err != nil {
				return nil, mapEntitlementDomainError(err)
			}
			usedStr := entservice.FormatRat(used)
			item.Used = &usedStr
			item.PeriodStart, item.PeriodEnd = &period.Start, period.End
			if ent.Limit != nil {
				rem, reached := entservice.Remaining(ent.Limit, used)
				remStr := entservice.FormatRat(rem)
				item.Remaining, item.LimitReached = &remStr, reached
			}
		}
		resp.Entitlements = append(resp.Entitlements, item)
	}
	return resp, nil
}

// Check memeriksa apakah pemakaian boleh ditambah. Hanya membaca: kuota tidak dipesan, sehingga dua
// pemeriksaan bersamaan dapat sama-sama lolos.
//
// Required — auth: user (platform admin / member dengan cid) atau service | scope: entitlements:read
func (uc *EntitlementUseCase) Check(ctx context.Context, actor *principal.Principal, companyID, solutionID string, req dto.CheckEntitlementsRequest) (*dto.CheckEntitlementsResponse, error) {
	if err := uc.authorize(ctx, actor, companyID, solutionID); err != nil {
		return nil, err
	}
	now := uc.now()
	e, err := uc.deps.Evaluator.evaluate(ctx, companyID, solutionID, now)
	if err != nil {
		return nil, mapEntitlementDomainError(err)
	}
	resp := &dto.CheckEntitlementsResponse{AccessMode: string(e.source.Access.Mode), Revision: e.revision, Results: make([]dto.CheckEntitlementResult, 0, len(req.Items))}
	start, end := e.source.Period()
	for _, it := range req.Items {
		ent, ok := e.find(it.Benefit)
		if !ok {
			return nil, mapEntitlementDomainError(domainerr.New(constant.CodeCheckBenefitUnknown))
		}
		adding, err := checkQuantity(it.Adding, big.NewRat(1, 1))
		if err != nil {
			return nil, mapEntitlementDomainError(err)
		}
		current, err := checkQuantity(it.Current, nil)
		if err != nil {
			return nil, mapEntitlementDomainError(err)
		}
		b := ent.Benefit
		// Angka milik platform tidak dapat diganti pemanggil.
		if b.IsMetered() && (current == nil || b.UsageSource.IsPlatform()) {
			if current, _, err = uc.deps.Usage.Used(ctx, b, companyID, start, end, now); err != nil {
				return nil, mapEntitlementDomainError(err)
			}
		}
		resp.Results = append(resp.Results, checkResult(e.source.Access.Mode, ent, current, adding))
	}
	return resp, nil
}

// checkResult memutuskan satu item; alasan pertama yang cocok dipakai.
func checkResult(mode subservice.AccessMode, ent ententity.Entitlement, current, adding *big.Rat) dto.CheckEntitlementResult {
	out := dto.CheckEntitlementResult{Benefit: ent.Benefit.Code.Value(), Unlimited: ent.Unlimited}
	numeric := ent.Benefit.ValueType.IsNumeric()
	exceeded := false
	if numeric {
		if current == nil {
			current = new(big.Rat)
		}
		wouldBe := new(big.Rat).Add(current, adding)
		s := entservice.FormatRat(wouldBe)
		out.WouldBe = &s
		if ent.Limit != nil {
			l := entservice.FormatRat(ent.Limit)
			out.Limit = &l
			exceeded = wouldBe.Cmp(ent.Limit) > 0
		}
	}
	included := ent.Granted && string(ent.Value) != "false"
	var reason string
	switch {
	case mode == subservice.AccessNone:
		reason = dto.CheckReasonNoSubscription
	case mode == subservice.AccessReadOnly:
		reason = dto.CheckReasonReadOnly
	case !included:
		reason = dto.CheckReasonNotIncluded
	case exceeded:
		reason = dto.CheckReasonLimitExceeded
	}
	if reason == "" {
		out.Allowed = true
	} else {
		out.Reason = &reason
	}
	return out
}

// Usage menampilkan pemakaian terkini semua benefit yang di-meter, termasuk yang tidak diberikan plan.
// code terisi = hanya benefit itu.
//
// Required — auth: user (platform admin / member dengan cid) atau service | scope: entitlements:read
func (uc *EntitlementUseCase) Usage(ctx context.Context, actor *principal.Principal, companyID, solutionID, code string) ([]dto.UsageItemResponse, error) {
	if err := uc.authorize(ctx, actor, companyID, solutionID); err != nil {
		return nil, err
	}
	now := uc.now()
	e, err := uc.deps.Evaluator.evaluate(ctx, companyID, solutionID, now)
	if err != nil {
		return nil, mapEntitlementDomainError(err)
	}
	start, end := e.source.Period()
	out := []dto.UsageItemResponse{}
	for _, ent := range e.items {
		b := ent.Benefit
		if !b.IsMetered() || (code != "" && b.Code.Value() != code) {
			continue
		}
		used, period, err := uc.deps.Usage.Used(ctx, b, companyID, start, end, now)
		if err != nil {
			return nil, mapEntitlementDomainError(err)
		}
		it := dto.UsageItemResponse{
			BenefitCode: b.Code.Value(), Name: b.Name, Unit: b.Unit, Metering: string(b.Metering), UsageSource: string(b.UsageSource),
			Enforcement: string(b.Enforcement), Granted: ent.Granted, Unlimited: ent.Unlimited, Used: entservice.FormatRat(used), PeriodStart: period.Start, PeriodEnd: period.End,
		}
		if ent.Limit != nil {
			rem, reached := entservice.Remaining(ent.Limit, used)
			limit, remaining := entservice.FormatRat(ent.Limit), entservice.FormatRat(rem)
			it.Limit, it.Remaining, it.LimitReached = &limit, &remaining, reached
		}
		out = append(out, it)
	}
	if code != "" && len(out) == 0 {
		return nil, mapEntitlementDomainError(domainerr.New(benefitconstant.CodeBenefitNotFound))
	}
	return out, nil
}
