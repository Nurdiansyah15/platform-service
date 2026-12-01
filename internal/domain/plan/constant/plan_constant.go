package constant

import domainerr "platform-service/internal/domain/errors"

const (
	CodePlanNotFound           domainerr.Code = "DOMAIN_PLAN_NOT_FOUND"
	CodePlanCodeDuplicate      domainerr.Code = "DOMAIN_PLAN_CODE_DUPLICATE"
	CodePlanCodeInvalid        domainerr.Code = "DOMAIN_PLAN_CODE_INVALID"
	CodePlanNameInvalid        domainerr.Code = "DOMAIN_PLAN_NAME_INVALID"
	CodePlanPriceModelInvalid  domainerr.Code = "DOMAIN_PLAN_PRICE_MODEL_INVALID"
	CodePlanUnitBenefitInvalid domainerr.Code = "DOMAIN_PLAN_UNIT_BENEFIT_INVALID"
	CodePlanTrialDaysInvalid   domainerr.Code = "DOMAIN_PLAN_TRIAL_DAYS_INVALID"
	CodePlanSelfServiceInvalid domainerr.Code = "DOMAIN_PLAN_SELF_SERVICE_INVALID"
	CodePlanDefaultInactive    domainerr.Code = "DOMAIN_PLAN_DEFAULT_INACTIVE"
	CodePlanDefaultConflict    domainerr.Code = "DOMAIN_PLAN_DEFAULT_CONFLICT"
	CodePlanIsDefault          domainerr.Code = "DOMAIN_PLAN_IS_DEFAULT"
	CodePlanInUse              domainerr.Code = "DOMAIN_PLAN_IN_USE"
	CodePlanBenefitNotFound    domainerr.Code = "DOMAIN_PLAN_BENEFIT_NOT_FOUND"
	CodePlanPersistenceFailed  domainerr.Code = "DOMAIN_PLAN_PERSISTENCE_FAILED"
	CodePlanQueryFailed        domainerr.Code = "DOMAIN_PLAN_QUERY_FAILED"

	CodeCycleCodeInvalid     domainerr.Code = "DOMAIN_PLAN_CYCLE_CODE_INVALID"
	CodeCycleMonthsInvalid   domainerr.Code = "DOMAIN_PLAN_CYCLE_MONTHS_INVALID"
	CodeCycleMonthsImmutable domainerr.Code = "DOMAIN_PLAN_CYCLE_MONTHS_IMMUTABLE"
	CodeCycleDuplicate       domainerr.Code = "DOMAIN_PLAN_CYCLE_DUPLICATE"
	CodeCycleRequired        domainerr.Code = "DOMAIN_PLAN_CYCLE_REQUIRED"
)

const (
	CodeMaxLength      = 100
	NameMaxLength      = 255
	CycleCodeMaxLength = 30
	CycleMaxMonths     = 120
	TrialMaxDays       = 365
)
