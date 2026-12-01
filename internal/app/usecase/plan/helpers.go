package plan

import (
	"errors"

	"platform-service/internal/app/apperror"
	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	"platform-service/internal/app/principal"
	benefitconstant "platform-service/internal/domain/benefit/constant"
	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/plan/constant"
	"platform-service/internal/domain/plan/entity"
	pricingconstant "platform-service/internal/domain/pricing/constant"
	pricingvo "platform-service/internal/domain/pricing/valueobject"
	solutionconstant "platform-service/internal/domain/solution/constant"
)

func mapPlanDomainError(err error) error {
	var de *domainerr.DomainError
	if !errors.As(err, &de) {
		return apperror.Internal(string(apperror.CodeInternal), err)
	}
	switch de.Code {
	case constant.CodePlanNotFound, constant.CodePlanBenefitNotFound, solutionconstant.CodeSolutionNotFound:
		return apperror.NotFound(string(de.Code))
	case constant.CodePlanCodeDuplicate, constant.CodePlanDefaultConflict, constant.CodePlanIsDefault, constant.CodePlanInUse:
		return apperror.Conflict(string(de.Code), err)
	case constant.CodePlanCodeInvalid, constant.CodePlanNameInvalid, constant.CodePlanPriceModelInvalid,
		constant.CodePlanUnitBenefitInvalid, constant.CodePlanTrialDaysInvalid, constant.CodePlanSelfServiceInvalid, constant.CodePlanDefaultInactive,
		constant.CodeCycleCodeInvalid, constant.CodeCycleMonthsInvalid, constant.CodeCycleMonthsImmutable, constant.CodeCycleDuplicate, constant.CodeCycleRequired,
		benefitconstant.CodeBenefitDeprecated,
		pricingconstant.CodePriceInvalid, pricingconstant.CodeCurrencyInvalid, pricingconstant.CodeBillingCycleInvalid,
		benefitconstant.CodeBenefitAssignmentDuplicate, benefitconstant.CodeBenefitAssignmentUnknown,
		benefitconstant.CodeBenefitSolutionMismatch, benefitconstant.CodeBenefitValueInvalid:
		return apperror.Unprocessable(string(de.Code), nil, err)
	default:
		return apperror.Internal(string(de.Code), err)
	}
}

func isPlatformAdmin(p *principal.Principal) bool {
	return p.IsUser() && p.IsPlatformAdmin
}

// seesPrivate — plan tidak publik terlihat oleh platform admin dan solution pemiliknya.
func seesPrivate(p *principal.Principal, solutionID string) bool {
	return isPlatformAdmin(p) || (p.IsService() && p.SolutionID == solutionID)
}

// cycleParams — nil tetap nil (tidak diubah).
func cycleParams(items []dto.PlanCycleInput) ([]entity.CycleParams, error) {
	if items == nil {
		return nil, nil
	}
	out := make([]entity.CycleParams, 0, len(items))
	for _, it := range items {
		price, err := pricingvo.ParsePriceJSON(it.Price)
		if err != nil {
			return nil, err
		}
		out = append(out, entity.CycleParams{Code: it.Code, Months: it.Months, Price: price, IsActive: it.IsActive})
	}
	return out, nil
}

func toPlanResponse(p *entity.Plan, allCycles bool) dto.PlanResponse {
	cycles := make([]dto.PlanCycleResponse, 0, len(p.Cycles))
	for _, c := range p.Cycles {
		if c.IsActive || allCycles {
			cycles = append(cycles, dto.PlanCycleResponse{ID: c.ID, Code: c.Code, Months: c.Months, Price: c.Price.String(), IsActive: c.IsActive})
		}
	}
	return dto.PlanResponse{
		ID: p.ID, SolutionID: p.SolutionID, Code: p.Code.Value(), Name: p.Name, Description: p.Description,
		Currency: p.Currency.String(), PriceModel: string(p.PriceModel), UnitBenefitID: p.UnitBenefitID, TrialDays: p.TrialDays,
		IsActive: p.IsActive, IsPublic: p.IsPublic, SelfService: p.SelfService, IsDefault: p.IsDefault, IsFeatured: p.IsFeatured,
		SortOrder: p.SortOrder, Cycles: cycles, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}

func auditDetail(p *entity.Plan) map[string]any {
	cycles := make([]map[string]any, 0, len(p.Cycles))
	for _, c := range p.Cycles {
		cycles = append(cycles, map[string]any{"code": c.Code, "months": c.Months, "price": c.Price.String(), "is_active": c.IsActive})
	}
	return map[string]any{
		"name": p.Name, "currency": p.Currency.String(), "price_model": string(p.PriceModel), "cycles": cycles,
		"trial_days": p.TrialDays, "is_active": p.IsActive, "is_public": p.IsPublic, "self_service": p.SelfService, "is_default": p.IsDefault,
	}
}

// toAssignedBenefitResponses memetakan read item benefit plan ke DTO.
func toAssignedBenefitResponses(items []port.AssignedBenefitReadItem) []dto.AssignedBenefitResponse {
	out := make([]dto.AssignedBenefitResponse, 0, len(items))
	for _, it := range items {
		out = append(out, dto.AssignedBenefitResponse{
			BenefitID: it.BenefitID, Code: it.Code, Name: it.Name, ValueType: it.ValueType,
			AggregationStrategy: it.AggregationStrategy, Unit: it.Unit, Metering: it.Metering, Value: it.Value,
		})
	}
	return out
}
