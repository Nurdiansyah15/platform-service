package constant

import domainerr "platform-service/internal/domain/errors"

const (
	CodeSubscriptionNotFound          domainerr.Code = "DOMAIN_SUBSCRIPTION_NOT_FOUND"
	CodeSubscriptionAlreadyLive       domainerr.Code = "DOMAIN_SUBSCRIPTION_ALREADY_LIVE"
	CodeSubscriptionNotLive           domainerr.Code = "DOMAIN_SUBSCRIPTION_NOT_LIVE"
	CodeSubscriptionStatusInvalid     domainerr.Code = "DOMAIN_SUBSCRIPTION_STATUS_INVALID"
	CodeSubscriptionSamePlan          domainerr.Code = "DOMAIN_SUBSCRIPTION_SAME_PLAN"
	CodeSubscriptionPlanUnavailable   domainerr.Code = "DOMAIN_SUBSCRIPTION_PLAN_UNAVAILABLE"
	CodeSubscriptionCycleUnavailable  domainerr.Code = "DOMAIN_SUBSCRIPTION_CYCLE_UNAVAILABLE"
	CodeSubscriptionPeriodInvalid     domainerr.Code = "DOMAIN_SUBSCRIPTION_PERIOD_INVALID"
	CodeSubscriptionTrialUnavailable  domainerr.Code = "DOMAIN_SUBSCRIPTION_TRIAL_UNAVAILABLE"
	CodeSubscriptionTrialUsed         domainerr.Code = "DOMAIN_SUBSCRIPTION_TRIAL_USED"
	CodeSubscriptionScheduleInvalid   domainerr.Code = "DOMAIN_SUBSCRIPTION_SCHEDULE_INVALID"
	CodeSubscriptionNoScheduledChange domainerr.Code = "DOMAIN_SUBSCRIPTION_NO_SCHEDULED_CHANGE"
	CodeSubscriptionNotReactivatable  domainerr.Code = "DOMAIN_SUBSCRIPTION_NOT_REACTIVATABLE"
	CodeSubscriptionUsageExceeds      domainerr.Code = "DOMAIN_SUBSCRIPTION_USAGE_EXCEEDS"
	CodeSubscriptionPlanNotSelectable domainerr.Code = "DOMAIN_SUBSCRIPTION_PLAN_NOT_SELECTABLE"
	CodePlanRequestNotFound           domainerr.Code = "DOMAIN_PLAN_REQUEST_NOT_FOUND"
	CodePlanRequestPending            domainerr.Code = "DOMAIN_PLAN_REQUEST_PENDING"
	CodePlanRequestDecided            domainerr.Code = "DOMAIN_PLAN_REQUEST_DECIDED"
	CodePlanRequestReasonRequired     domainerr.Code = "DOMAIN_PLAN_REQUEST_REASON_REQUIRED"
	CodePlanRequestNotNeeded          domainerr.Code = "DOMAIN_PLAN_REQUEST_NOT_NEEDED"
	// CodeSubscriptionRequired — solution mewajibkan langganan dan akses company none.
	CodeSubscriptionRequired          domainerr.Code = "DOMAIN_SUBSCRIPTION_REQUIRED"
	CodeGateConsole                   domainerr.Code = "DOMAIN_GATE_CONSOLE"
	CodeGateNoDefaultPlan             domainerr.Code = "DOMAIN_GATE_NO_DEFAULT_PLAN"
	CodeGateConfirmRequired           domainerr.Code = "DOMAIN_GATE_CONFIRM_REQUIRED"
	CodeSubscriptionCompanyInactive   domainerr.Code = "DOMAIN_SUBSCRIPTION_COMPANY_INACTIVE"
	CodeSubscriptionPersistenceFailed domainerr.Code = "DOMAIN_SUBSCRIPTION_PERSISTENCE_FAILED"
	CodeSubscriptionQueryFailed       domainerr.Code = "DOMAIN_SUBSCRIPTION_QUERY_FAILED"

	CodeSubscriptionAddonNotFound      domainerr.Code = "DOMAIN_SUBSCRIPTION_ADDON_NOT_FOUND"
	CodeSubscriptionAddonAlreadyActive domainerr.Code = "DOMAIN_SUBSCRIPTION_ADDON_ALREADY_ACTIVE"
	CodeSubscriptionAddonUnavailable   domainerr.Code = "DOMAIN_SUBSCRIPTION_ADDON_UNAVAILABLE"
	CodeSubscriptionAddonQuantity      domainerr.Code = "DOMAIN_SUBSCRIPTION_ADDON_QUANTITY_INVALID"
)
