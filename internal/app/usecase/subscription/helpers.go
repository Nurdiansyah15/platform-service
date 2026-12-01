package subscription

import (
	"encoding/json"
	"errors"
	"time"

	"platform-service/internal/app/apperror"
	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	"platform-service/internal/app/principal"
	authzconstant "platform-service/internal/domain/authz/constant"
	domainerr "platform-service/internal/domain/errors"
	orgconstant "platform-service/internal/domain/organization/constant"
	orgservice "platform-service/internal/domain/organization/service"
	planconstant "platform-service/internal/domain/plan/constant"
	pricingconstant "platform-service/internal/domain/pricing/constant"
	pricingvo "platform-service/internal/domain/pricing/valueobject"
	solutionconstant "platform-service/internal/domain/solution/constant"
	"platform-service/internal/domain/subscription/constant"
	"platform-service/internal/domain/subscription/entity"
	"platform-service/internal/domain/subscription/event"
)

func mapSubscriptionDomainError(err error) error {
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae
	}
	var de *domainerr.DomainError
	if !errors.As(err, &de) {
		return apperror.Internal(string(apperror.CodeInternal), err)
	}
	switch de.Code {
	case planconstant.CodePlanNotFound, constant.CodeSubscriptionNotFound, constant.CodePlanRequestNotFound, solutionconstant.CodeSolutionNotFound, constant.CodeSubscriptionAddonNotFound, orgconstant.CodeCompanyNotFound:
		return apperror.NotFound(string(de.Code))
	case orgconstant.CodeCompanyNotSelected:
		return apperror.Forbidden(apperror.MsgCompanyNotSelected)
	case orgconstant.CodeCompanyAccessDenied, orgconstant.CodeCompanyNotActive, authzconstant.CodeAdminPermissionDenied:
		return apperror.Forbidden(string(de.Code))
	case constant.CodeSubscriptionAlreadyLive, constant.CodeSubscriptionNotLive, constant.CodeSubscriptionTrialUsed, constant.CodePlanRequestPending, constant.CodePlanRequestDecided,
		constant.CodeSubscriptionScheduleInvalid, constant.CodeSubscriptionNoScheduledChange, constant.CodeSubscriptionNotReactivatable, constant.CodeSubscriptionAddonAlreadyActive, constant.CodeGateConfirmRequired:
		return apperror.Conflict(string(de.Code), err)
	case constant.CodeSubscriptionPlanNotSelectable, constant.CodePlanRequestReasonRequired, constant.CodePlanRequestNotNeeded,
		constant.CodeSubscriptionPeriodInvalid, constant.CodeSubscriptionTrialUnavailable, pricingconstant.CodePriceInvalid, constant.CodeSubscriptionStatusInvalid, constant.CodeSubscriptionSamePlan, constant.CodeSubscriptionPlanUnavailable, constant.CodeSubscriptionCycleUnavailable,
		constant.CodeGateConsole, constant.CodeGateNoDefaultPlan, constant.CodeSubscriptionCompanyInactive, constant.CodeSubscriptionAddonUnavailable, constant.CodeSubscriptionAddonQuantity:
		return apperror.Unprocessable(string(de.Code), nil, err)
	default:
		return apperror.Internal(string(de.Code), err)
	}
}

func isDomainCode(err error, code domainerr.Code) bool {
	var de *domainerr.DomainError
	return errors.As(err, &de) && de.Code == code
}

func accessorOf(p *principal.Principal) orgservice.Accessor {
	a := orgservice.Accessor{UserID: p.UserID, ActiveCompanyID: p.CompanyID, IsPlatformAdmin: p.IsUser() && p.IsPlatformAdmin}
	if p.IsService() {
		a.ServiceSolutionID = p.SolutionID
	}
	return a
}

func subscriptionEvent(eventType string, s *entity.Subscription, previousPlan, previousStatus string) port.OutboxEvent {
	return port.OutboxEvent{
		EventType:  eventType,
		CompanyID:  &s.CompanyID,
		SolutionID: &s.SolutionID,
		Payload: event.SubscriptionPayload{
			ID: s.ID, CompanyID: s.CompanyID, SolutionID: s.SolutionID, PlanID: s.PlanID, Status: s.Status.String(),
			PreviousPlanID: previousPlan, PreviousStatus: previousStatus, BillingCycle: s.BillingCycle,
			CurrentPeriodEnd: s.CurrentPeriodEnd, TrialEndsAt: s.TrialEndsAt, PendingPlanID: s.PendingPlanID,
			CancelAtPeriodEnd: s.CancelAtPeriodEnd, AutoRenew: s.AutoRenew, UpdatedAt: s.UpdatedAt,
		},
	}
}

func subscriptionAddonEvent(eventType string, s *entity.Subscription, a *entity.SubscriptionAddon) port.OutboxEvent {
	return port.OutboxEvent{
		EventType:  eventType,
		CompanyID:  &s.CompanyID,
		SolutionID: &s.SolutionID,
		Payload: event.SubscriptionAddonPayload{
			ID: a.ID, SubscriptionID: s.ID, CompanyID: s.CompanyID, SolutionID: s.SolutionID, AddonID: a.AddonID,
			Quantity: a.Quantity, Status: string(a.Status), UpdatedAt: a.UpdatedAt,
		},
	}
}

func entitlementChanged(s *entity.Subscription, reason string, now time.Time) port.OutboxEvent {
	return port.OutboxEvent{
		EventType:  event.TypeEntitlementChanged,
		CompanyID:  &s.CompanyID,
		SolutionID: &s.SolutionID,
		Payload: event.EntitlementChangedPayload{
			CompanyID: s.CompanyID, SolutionID: s.SolutionID, SubscriptionID: s.ID, Reason: reason, OccurredAt: now.UTC(),
		},
	}
}

func isPlatformAdmin(p *principal.Principal) bool { return p.IsUser() && p.IsPlatformAdmin }

// priceParam — kosong / null → nil.
func priceParam(raw json.RawMessage) (*pricingvo.Price, error) {
	v, err := pricingvo.ParsePriceJSON(raw)
	if err != nil || v == "" {
		return nil, err
	}
	p, err := pricingvo.NewPrice(v)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func isJSONNull(raw json.RawMessage) bool { return string(raw) == "null" }

// toSubscriptionResponse — internal = pemanggil platform admin (melihat catatan internal).
func toSubscriptionResponse(it port.SubscriptionReadItem, internal bool) dto.SubscriptionResponse {
	out := dto.SubscriptionResponse{
		ID: it.ID, CompanyID: it.CompanyID, SolutionID: it.SolutionID, SolutionCode: it.SolutionCode, SolutionName: it.SolutionName, CompanyName: it.CompanyName,
		PlanID: it.PlanID, PlanCode: it.PlanCode, PlanName: it.PlanName, Status: it.Status, BillingCycle: it.BillingCycle,
		CurrentPeriodStart: it.CurrentPeriodStart, CurrentPeriodEnd: it.CurrentPeriodEnd,
		PriceAtPurchase: it.PriceAtPurchase, Currency: it.Currency, CreatedAt: it.CreatedAt, UpdatedAt: it.UpdatedAt,
		TrialEndsAt: it.TrialEndsAt, ConvertAfterTrial: it.ConvertAfterTrial, AutoRenew: it.AutoRenew, CancelAtPeriodEnd: it.CancelAtPeriodEnd,
		CanceledAt: it.CanceledAt, PausedAt: it.PausedAt, CustomPrice: it.CustomPrice,
	}
	if it.PendingPlanID != nil {
		out.ScheduledChange = &dto.ScheduledChangeResponse{PlanID: *it.PendingPlanID, PlanCode: *it.PendingPlanCode, PlanName: *it.PendingPlanName, BillingCycle: *it.PendingCycle}
		if it.CurrentPeriodEnd != nil {
			out.ScheduledChange.EffectiveAt = *it.CurrentPeriodEnd
		}
	}
	if internal {
		out.Note = it.Note
	}
	return out
}

func toSubscriptionAddonResponse(it port.SubscriptionAddonReadItem) dto.SubscriptionAddonResponse {
	return dto.SubscriptionAddonResponse{
		ID: it.ID, SubscriptionID: it.SubscriptionID, AddonID: it.AddonID, AddonCode: it.AddonCode, AddonName: it.AddonName,
		Quantity: it.Quantity, UnitPriceAtPurchase: it.UnitPriceAtPurchase, Currency: it.Currency, Status: it.Status,
		CreatedAt: it.CreatedAt, UpdatedAt: it.UpdatedAt,
	}
}
