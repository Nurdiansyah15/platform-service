package constant

import domainerr "platform-service/internal/domain/errors"

const (
	CodeEntitlementQueryFailed       domainerr.Code = "DOMAIN_ENTITLEMENT_QUERY_FAILED"
	CodeEntitlementPersistenceFailed domainerr.Code = "DOMAIN_ENTITLEMENT_PERSISTENCE_FAILED"
	CodeOverrideNotFound             domainerr.Code = "DOMAIN_ENTITLEMENT_OVERRIDE_NOT_FOUND"
	CodeOverrideReasonRequired       domainerr.Code = "DOMAIN_ENTITLEMENT_OVERRIDE_REASON_REQUIRED"
	CodeOverrideExpired              domainerr.Code = "DOMAIN_ENTITLEMENT_OVERRIDE_EXPIRED"
	CodeCheckBenefitUnknown          domainerr.Code = "DOMAIN_ENTITLEMENT_CHECK_BENEFIT_UNKNOWN"
	CodeCheckQuantityInvalid         domainerr.Code = "DOMAIN_ENTITLEMENT_CHECK_QUANTITY_INVALID"
	CodeSeatLimitReached             domainerr.Code = "DOMAIN_SEAT_LIMIT_REACHED"
	CodeBranchLimitReached           domainerr.Code = "DOMAIN_BRANCH_LIMIT_REACHED"
)

const ReasonMaxLength = 500
