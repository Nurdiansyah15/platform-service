package constant

import domainerr "platform-service/internal/domain/errors"

const (
	CodeBenefitNotFound            domainerr.Code = "DOMAIN_BENEFIT_NOT_FOUND"
	CodeBenefitCodeDuplicate       domainerr.Code = "DOMAIN_BENEFIT_CODE_DUPLICATE"
	CodeBenefitCodeInvalid         domainerr.Code = "DOMAIN_BENEFIT_CODE_INVALID"
	CodeBenefitNameInvalid         domainerr.Code = "DOMAIN_BENEFIT_NAME_INVALID"
	CodeBenefitUnitInvalid         domainerr.Code = "DOMAIN_BENEFIT_UNIT_INVALID"
	CodeBenefitValueTypeInvalid    domainerr.Code = "DOMAIN_BENEFIT_VALUE_TYPE_INVALID"
	CodeBenefitAggregationInvalid  domainerr.Code = "DOMAIN_BENEFIT_AGGREGATION_INVALID"
	CodeBenefitMeteringInvalid     domainerr.Code = "DOMAIN_BENEFIT_METERING_INVALID"
	CodeBenefitUsageResetInvalid   domainerr.Code = "DOMAIN_BENEFIT_USAGE_RESET_INVALID"
	CodeBenefitValueInvalid        domainerr.Code = "DOMAIN_BENEFIT_VALUE_INVALID"
	CodeBenefitAssignmentDuplicate domainerr.Code = "DOMAIN_BENEFIT_ASSIGNMENT_DUPLICATE"
	CodeBenefitAssignmentUnknown   domainerr.Code = "DOMAIN_BENEFIT_ASSIGNMENT_UNKNOWN"
	CodeBenefitSolutionMismatch    domainerr.Code = "DOMAIN_BENEFIT_SOLUTION_MISMATCH"
	CodeBenefitUsageSourceInvalid  domainerr.Code = "DOMAIN_BENEFIT_USAGE_SOURCE_INVALID"
	CodeBenefitEnforcementInvalid  domainerr.Code = "DOMAIN_BENEFIT_ENFORCEMENT_INVALID"
	CodeBenefitStatusInvalid       domainerr.Code = "DOMAIN_BENEFIT_STATUS_INVALID"
	CodeBenefitGroupInvalid        domainerr.Code = "DOMAIN_BENEFIT_GROUP_INVALID"
	CodeBenefitImmutable           domainerr.Code = "DOMAIN_BENEFIT_IMMUTABLE"
	CodeBenefitSyncManaged         domainerr.Code = "DOMAIN_BENEFIT_SYNC_MANAGED"
	CodeBenefitSourceConflict      domainerr.Code = "DOMAIN_BENEFIT_SOURCE_CONFLICT"
	CodeBenefitDefinitionDuplicate domainerr.Code = "DOMAIN_BENEFIT_DEFINITION_DUPLICATE"
	CodeBenefitInUse               domainerr.Code = "DOMAIN_BENEFIT_IN_USE"
	CodeBenefitDeprecated          domainerr.Code = "DOMAIN_BENEFIT_DEPRECATED"
	CodeBenefitSyncForbidden       domainerr.Code = "DOMAIN_BENEFIT_SYNC_FORBIDDEN"
	CodeBenefitVersionInvalid      domainerr.Code = "DOMAIN_BENEFIT_VERSION_INVALID"
	CodeBenefitPersistenceFailed   domainerr.Code = "DOMAIN_BENEFIT_PERSISTENCE_FAILED"
	CodeBenefitQueryFailed         domainerr.Code = "DOMAIN_BENEFIT_QUERY_FAILED"
)

const (
	CodeMaxLength    = 100
	NameMaxLength    = 255
	UnitMaxLength    = 50
	GroupMaxLength   = 100
	VersionMaxLength = 50
)
