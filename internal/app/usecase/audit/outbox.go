// Package audit berisi usecase jejak audit dan pencatat audit dari event outbox.
package audit

import (
	"context"

	"platform-service/internal/app/port"
	"platform-service/internal/domain/audit/constant"
	sessionevent "platform-service/internal/domain/authsession/event"
	authzevent "platform-service/internal/domain/authz/event"
	entevent "platform-service/internal/domain/entitlement/event"
	orgevent "platform-service/internal/domain/organization/event"
	roleevent "platform-service/internal/domain/role/event"
	importevent "platform-service/internal/domain/solutionimport/event"
	subevent "platform-service/internal/domain/subscription/event"
	userevent "platform-service/internal/domain/user/event"
)

// Outbox membungkus EventOutbox: setiap perubahan yang menulis event ikut dicatat di audit, dalam
// transaksi yang sama, tanpa pemanggilan terpisah di usecase.
type Outbox struct {
	next port.EventOutbox
	log  port.AuditLog
}

func NewOutbox(next port.EventOutbox, log port.AuditLog) *Outbox {
	return &Outbox{next: next, log: log}
}

func (o *Outbox) Append(ctx context.Context, events ...port.OutboxEvent) error {
	if err := o.next.Append(ctx, events...); err != nil {
		return err
	}
	for _, ev := range events {
		if skipped[ev.EventType] {
			continue
		}
		if err := o.log.Record(ctx, entryOf(ev)); err != nil {
			return err
		}
	}
	return nil
}

// skipped — bukan aksi (turunan sistem), atau dicatat eksplisit dengan rincian yang lebih tepat.
var skipped = map[string]bool{
	userevent.TypeUserUpdated:       true,
	entevent.TypeUsageLimitReached:  true,
	subevent.TypeEntitlementChanged: true,
}

// entryOf memilih sendiri isi metadata: payload event memuat identifier yang tidak boleh masuk audit.
func entryOf(ev port.OutboxEvent) port.AuditEntry {
	e := port.AuditEntry{Action: ev.EventType, CompanyID: ev.CompanyID, SolutionID: ev.SolutionID}
	switch p := ev.Payload.(type) {
	case orgevent.CompanyPayload:
		e.TargetType, e.TargetID = constant.TargetCompany, p.ID
		e.Metadata = map[string]any{"name": p.Name, "slug": p.Slug, "status": p.Status, "timezone": p.Timezone}
	case orgevent.BranchPayload:
		e.TargetType, e.TargetID = constant.TargetBranch, p.ID
		e.Metadata = map[string]any{"code": p.Code, "name": p.Name, "status": p.Status, "timezone": p.Timezone}
	case orgevent.SolutionBranchPayload:
		e.TargetType, e.TargetID = constant.TargetBranch, p.BranchID
		e.Metadata = map[string]any{"activated_by": p.ActivatedBy}
	case orgevent.CompanyMemberPayload:
		e.TargetType, e.TargetID = constant.TargetUser, p.UserID
		e.Metadata = map[string]any{"status": p.Status}
	case roleevent.RolePayload:
		e.TargetType, e.TargetID = constant.TargetRole, p.ID
		e.Metadata = map[string]any{"code": p.Code, "name": p.Name, "is_system": p.IsSystem}
		if ev.EventType == roleevent.TypeRolePermissionsChanged {
			e.Metadata["permissions"] = p.Permissions
		}
	case authzevent.RoleAssignmentPayload:
		e.TargetType, e.TargetID = constant.TargetUser, p.UserID
		e.Metadata = map[string]any{"assignment_id": p.ID, "role_id": p.RoleID, "role_code": p.RoleCode, "scope_values": p.ScopeValues}
	case userevent.UserPayload:
		e.TargetType, e.TargetID = constant.TargetUser, p.UserID
		e.Metadata = map[string]any{"status": p.Status}
	case sessionevent.SessionsRevokedPayload:
		e.TargetType, e.TargetID = constant.TargetUser, p.UserID
		e.Metadata = map[string]any{"reason": p.Reason, "count": len(p.SessionIDs)}
	case subevent.SubscriptionPayload:
		e.TargetType, e.TargetID = constant.TargetSubscription, p.ID
		e.Metadata = map[string]any{"plan_id": p.PlanID, "status": p.Status, "billing_cycle": p.BillingCycle,
			"current_period_end": p.CurrentPeriodEnd, "trial_ends_at": p.TrialEndsAt, "pending_plan_id": p.PendingPlanID,
			"cancel_at_period_end": p.CancelAtPeriodEnd, "auto_renew": p.AutoRenew}
	case subevent.SubscriptionAddonPayload:
		e.TargetType, e.TargetID = constant.TargetSubscription, p.SubscriptionID
		e.Metadata = map[string]any{"addon_id": p.AddonID, "quantity": p.Quantity, "status": p.Status}
	case importevent.CompanyImportedPayload:
		// Ringkasan run impor (satu catatan per run): ref lokal dan jumlah, tanpa identifier.
		e.TargetType, e.TargetID = constant.TargetCompany, p.CompanyID
		e.Metadata = map[string]any{"import_id": p.ImportID, "source_system": p.SourceSystem, "source_instance": p.SourceInstance,
			"company_ref": p.CompanyRef, "mode": p.Mode, "run": p.Run, "counts": p.Counts}
	}
	return e
}
