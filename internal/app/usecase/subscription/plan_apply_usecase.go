package subscription

import (
	"bytes"
	"context"
	"encoding/json"
	"time"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	auditconstant "platform-service/internal/domain/audit/constant"
	benefitentity "platform-service/internal/domain/benefit/entity"
	ententity "platform-service/internal/domain/entitlement/entity"
	entservice "platform-service/internal/domain/entitlement/service"
	"platform-service/internal/domain/subscription/entity"
)

const applyReportLimit = 200

// ApplyPlan menyegarkan snapshot seluruh subscription live sebuah plan dengan benefit plan saat ini.
// Tiap subscription diproses di transaksinya sendiri; bila terputus di tengah, panggilan ulang
// melanjutkan karena yang sudah sama dilewati. Harga, periode, dan add-on tidak berubah.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *SubscriptionUseCase) ApplyPlan(ctx context.Context, planID string, req dto.ApplyPlanRequest) (*dto.ApplyPlanResponse, error) {
	p, err := uc.deps.Plans.FindByID(ctx, planID)
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	benefits, err := uc.deps.Benefits.ListBySolution(ctx, p.SolutionID)
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	ids, err := uc.deps.Subscriptions.ListLiveIDsByPlan(ctx, p.ID)
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}

	resp := &dto.ApplyPlanResponse{DryRun: req.DryRun, Reduced: []dto.ApplyPlanReducedResponse{}}
	for _, id := range ids {
		var impact *planImpact
		err := uc.withSubscription(ctx, id, func(ctx context.Context, s *entity.Subscription) error {
			if s.PlanID != p.ID || !s.Status.IsLive() {
				return nil // berganti plan / berakhir sejak daftar dibaca
			}
			var err error
			impact, err = uc.planImpact(ctx, s, benefits, uc.now())
			if err != nil || req.DryRun || !impact.changed {
				return err
			}
			return uc.applySnapshot(ctx, s, impact)
		})
		if err != nil {
			return nil, mapSubscriptionDomainError(err)
		}
		if impact == nil {
			continue
		}
		resp.Subscriptions++
		if impact.changed {
			resp.Changed++
		}
		if len(impact.reduced) == 0 {
			continue
		}
		resp.ReducedCount++
		if len(resp.Reduced) < applyReportLimit {
			company, err := uc.deps.Companies.FindByID(ctx, impact.companyID)
			if err != nil {
				return nil, mapSubscriptionDomainError(err)
			}
			resp.Reduced = append(resp.Reduced, dto.ApplyPlanReducedResponse{
				SubscriptionID: id, CompanyID: company.ID, CompanyName: company.Name, Benefits: impact.reduced,
			})
		}
	}
	return resp, nil
}

// planImpact adalah selisih snapshot plan tersimpan dengan benefit plan saat ini.
type planImpact struct {
	companyID string
	rows      []entity.BenefitSnapshot
	changed   bool
	reduced   []dto.ApplyPlanBenefitResponse
	// reductions sama dengan reduced, beserta nilai terhitungnya.
	reductions []reduction
}

func (uc *SubscriptionUseCase) planImpact(ctx context.Context, s *entity.Subscription, benefits []*benefitentity.Benefit, now time.Time) (*planImpact, error) {
	current, err := uc.deps.EffectiveSnapshots.EffectiveSnapshots(ctx, s.ID)
	if err != nil {
		return nil, err
	}
	rows, err := uc.snapshots.ForPlan(ctx, s, now)
	if err != nil {
		return nil, err
	}
	before, after := map[string][]ententity.SnapshotValue{}, map[string][]ententity.SnapshotValue{}
	plan := map[string]json.RawMessage{}
	for _, v := range current {
		before[v.BenefitID] = append(before[v.BenefitID], v)
		if v.FromAddon {
			after[v.BenefitID] = append(after[v.BenefitID], v)
		} else {
			plan[v.BenefitID] = v.Value
		}
	}
	out := &planImpact{companyID: s.CompanyID, rows: rows, changed: len(rows) != len(plan)}
	for _, r := range rows {
		after[r.BenefitID] = append(after[r.BenefitID], ententity.SnapshotValue{BenefitID: r.BenefitID, Value: r.Value, Quantity: 1, AttachedAt: r.CreatedAt})
		// Keduanya JSONB, sehingga bentuk teksnya sudah dinormalkan Postgres.
		if old, ok := plan[r.BenefitID]; !ok || !bytes.Equal(old, r.Value) {
			out.changed = true
		}
	}
	overrides, err := uc.deps.Overrides.List(ctx, s.CompanyID, s.SolutionID)
	if err != nil {
		return nil, err
	}
	overridden := map[string]bool{}
	for _, o := range overrides {
		overridden[o.BenefitID] = o.ActiveAt(now)
	}
	for _, b := range benefits {
		if overridden[b.ID] {
			continue // hasil akhirnya tidak mengikuti plan
		}
		was, is := entservice.Calculate(b, before[b.ID]), entservice.Calculate(b, after[b.ID])
		if entservice.IsReduced(was, is) {
			out.reductions = append(out.reductions, reduction{before: was, after: is})
			out.reduced = append(out.reduced, dto.ApplyPlanBenefitResponse{Code: b.Code.Value(), From: was.Value, To: is.Value})
		}
	}
	return out, nil
}

func (uc *SubscriptionUseCase) applySnapshot(ctx context.Context, s *entity.Subscription, impact *planImpact) error {
	if err := uc.deps.Snapshots.ReplacePlanSnapshots(ctx, s.ID, impact.rows); err != nil {
		return err
	}
	if err := uc.deps.Audit.Record(ctx, port.AuditEntry{
		Action: auditconstant.ActionPlanApplied, CompanyID: &s.CompanyID, SolutionID: &s.SolutionID,
		TargetType: auditconstant.TargetSubscription, TargetID: s.ID,
		Metadata: map[string]any{"plan_id": s.PlanID, "reduced": len(impact.reduced)},
	}); err != nil {
		return err
	}
	return uc.deps.Outbox.Append(ctx, entitlementChanged(s, "plan_applied", uc.now()))
}
