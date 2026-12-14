// Package constant berisi katalog aksi audit.
package constant

import domainerr "platform-service/internal/domain/errors"

const (
	CodeAuditPersistenceFailed domainerr.Code = "DOMAIN_AUDIT_PERSISTENCE_FAILED"
	CodeAuditQueryFailed       domainerr.Code = "DOMAIN_AUDIT_QUERY_FAILED"
)

// Aksi yang tidak punya event outbox. Aksi lain memakai nama event-nya (mis. company_member.added).
const (
	ActionLogin              = "auth.login"
	ActionSSOLogin           = "auth.sso_login"
	ActionLoginFailed        = "auth.login_failed"
	ActionLoginLocked        = "auth.login_locked"
	ActionRefreshTokenReused = "auth.refresh_token_reused"
	ActionClientAuthFailed   = "auth.client_failed"
	ActionAccessDenied       = "access.denied"

	ActionUserCreated              = "user.created"
	ActionUserPlatformAdminChanged = "user.platform_admin_changed"
	ActionUserPasswordChanged      = "user.password_changed"
	ActionUserPasswordCheckFailed  = "user.password_check_failed"
	ActionUserResetIssued          = "user.password_reset_issued"
	ActionUserActivationIssued     = "user.activation_issued"
	ActionUserIdentifiersChanged   = "user.identifiers_changed"
	ActionUserEmailChangeRequested = "user.email_change_requested"
	ActionUserEmailVerified        = "user.email_verified"

	ActionClientCreated          = "client.created"
	ActionClientUpdated          = "client.updated"
	ActionClientRevoked          = "client.revoked"
	ActionClientSecretRotated    = "client.secret_rotated"
	ActionSolutionCreated        = "solution.created"
	ActionSolutionUpdated        = "solution.updated"
	ActionSolutionAccessMode     = "solution.access_mode_changed"
	ActionSolutionEnrolled       = "solution.companies_enrolled"
	ActionWebhookEndpointCreated = "webhook_endpoint.created"
	ActionWebhookEndpointUpdated = "webhook_endpoint.updated"
	ActionWebhookEndpointDeleted = "webhook_endpoint.deleted"
	ActionWebhookSecretRotated   = "webhook_endpoint.secret_rotated"
	ActionWebhookDeliveryRetried = "webhook_endpoint.delivery_retried"

	ActionPlanCreated          = "plan.created"
	ActionPlanUpdated          = "plan.updated"
	ActionPlanArchived         = "plan.archived"
	ActionPlanBenefitsChanged  = "plan.benefits_changed"
	ActionPlanApplied          = "plan.applied"
	ActionAddonCreated         = "addon.created"
	ActionAddonUpdated         = "addon.updated"
	ActionAddonArchived        = "addon.archived"
	ActionAddonBenefitsChanged = "addon.benefits_changed"
	ActionBenefitCreated       = "benefit.created"
	ActionBenefitUpdated       = "benefit.updated"
	ActionPlanRequestCreated   = "plan_request.created"
	ActionPlanRequestApproved  = "plan_request.approved"
	ActionPlanRequestRejected  = "plan_request.rejected"
	ActionPlanRequestCanceled  = "plan_request.canceled"
	ActionOverrideSet          = "entitlement_override.set"
	ActionOverrideRemoved      = "entitlement_override.removed"
	ActionBenefitCatalogSynced = "benefit.catalog_synced"

	ActionImportCompleted = "solution_import.completed"
	ActionImportReverted  = "solution_import.reverted"
)

const (
	TargetUser            = "user"
	TargetCompany         = "company"
	TargetBranch          = "branch"
	TargetRole            = "role"
	TargetSubscription    = "subscription"
	TargetClient          = "client"
	TargetSolution        = "solution"
	TargetWebhookEndpoint = "webhook_endpoint"
	TargetPlan            = "plan"
	TargetAddon           = "addon"
	TargetPlanRequest     = "plan_request"
	TargetBenefit         = "benefit"
	TargetRoute           = "route"
	TargetImport          = "solution_import"
)

const (
	ActorUser      = "user"
	ActorAdmin     = "admin" // platform admin
	ActorService   = "service"
	ActorSystem    = "system"
	ActorAnonymous = "anonymous"
)
