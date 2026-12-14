package constant

import domainerr "platform-service/internal/domain/errors"

const (
	CodeWebhookNotFound          domainerr.Code = "DOMAIN_WEBHOOK_NOT_FOUND"
	CodeWebhookURLInvalid        domainerr.Code = "DOMAIN_WEBHOOK_URL_INVALID"
	CodeWebhookEventTypeInvalid  domainerr.Code = "DOMAIN_WEBHOOK_EVENT_TYPE_INVALID"
	CodeWebhookPersistenceFailed domainerr.Code = "DOMAIN_WEBHOOK_PERSISTENCE_FAILED"
	CodeWebhookQueryFailed       domainerr.Code = "DOMAIN_WEBHOOK_QUERY_FAILED"
	// CodeWebhookDisabled — retry ditolak karena endpoint dimatikan.
	CodeWebhookDisabled    domainerr.Code = "DOMAIN_WEBHOOK_DISABLED"
	CodeDeliveryNotFound   domainerr.Code = "DOMAIN_WEBHOOK_DELIVERY_NOT_FOUND"
	CodeDeliveryPending    domainerr.Code = "DOMAIN_WEBHOOK_DELIVERY_PENDING"
	CodeEventCursorInvalid domainerr.Code = "DOMAIN_EVENT_CURSOR_INVALID"
)

// EventTypes adalah katalog event (spec §2.9). Endpoint hanya boleh berlangganan event ini.
var EventTypes = []string{
	"user.updated", "user.status_changed", "user.sessions_revoked",
	"company.created", "company.updated", "company.deleted", "company.imported",
	"company_member.added", "company_member.updated", "company_member.removed",
	"branch.created", "branch.updated", "branch.deleted",
	"solution_branch.activated", "solution_branch.deactivated",
	"subscription.created", "subscription.updated", "subscription.renewed", "subscription.plan_changed", "subscription.status_changed",
	"subscription_addon.added", "subscription_addon.updated", "subscription_addon.removed",
	"entitlement.changed",
	"role.created", "role.updated", "role.deleted", "role.permissions_changed", "role_assignment.created", "role_assignment.deleted",
	"usage.limit_reached",
	"license.installed", "license.state_changed", "license.expiring",
}

// NotEmittedEventTypes — terdaftar di katalog, tetapi belum pernah ditulis platform.
var NotEmittedEventTypes = map[string]bool{
	"company.deleted":   true,
	"license.installed": true, "license.state_changed": true, "license.expiring": true,
}

// EventTypeTest — event kirim uji; tidak dapat dilanggan dan tidak disimpan di outbox.
const EventTypeTest = "webhook.test"

// Kebijakan retry pengiriman.
const (
	MaxDeliveryAttempts = 8
	ResponseExcerptMax  = 500
)
