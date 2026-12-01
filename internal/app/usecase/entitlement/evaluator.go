package entitlement

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	benefitentity "platform-service/internal/domain/benefit/entity"
	benefitrepo "platform-service/internal/domain/benefit/repository"
	ententity "platform-service/internal/domain/entitlement/entity"
	entservice "platform-service/internal/domain/entitlement/service"
)

// Evaluator menghitung hak company atas semua benefit satu solution beserta revisinya. Dipakai bersama
// respons entitlement dan event entitlement.changed, sehingga revisinya selalu sama.
type Evaluator struct {
	benefits benefitrepo.BenefitRepository
	resolver *entservice.Resolver
}

func NewEvaluator(benefits benefitrepo.BenefitRepository, resolver *entservice.Resolver) *Evaluator {
	return &Evaluator{benefits: benefits, resolver: resolver}
}

type evaluation struct {
	source   *entservice.Source
	items    []ententity.Entitlement
	revision string
}

// find mencari benefit menurut code.
func (e *evaluation) find(code string) (ententity.Entitlement, bool) {
	for _, it := range e.items {
		if it.Benefit.Code.Value() == code {
			return it, true
		}
	}
	return ententity.Entitlement{}, false
}

func (ev *Evaluator) evaluate(ctx context.Context, companyID, solutionID string, now time.Time) (*evaluation, error) {
	benefits, err := ev.benefits.ListBySolution(ctx, solutionID)
	if err != nil {
		return nil, err
	}
	src, err := ev.resolver.Resolve(ctx, companyID, solutionID, now)
	if err != nil {
		return nil, err
	}
	out := &evaluation{source: src, items: make([]ententity.Entitlement, 0, len(benefits))}
	for _, b := range benefits {
		out.items = append(out.items, src.Entitlement(b))
	}
	out.revision, err = revisionOf(out)
	return out, err
}

type revisionItem struct {
	Code    string
	Type    string
	Granted bool
	Value   json.RawMessage
}

// revisionOf — sidik dari semua yang menentukan hak. Pemakaian tidak termasuk.
func revisionOf(e *evaluation) (string, error) {
	src := e.source
	v := struct {
		Mode              string
		Grace, Next       *time.Time
		Sub, Status, Plan string
		End, Trial        *time.Time
		Items             []revisionItem
	}{Mode: string(src.Access.Mode), Grace: src.Access.GraceEndsAt, Next: src.NextChangeAt()}
	if s := src.Subscription; s != nil {
		v.Sub, v.Status, v.Plan, v.End, v.Trial = s.ID, s.Status.String(), s.PlanID, s.CurrentPeriodEnd, s.TrialEndsAt
	}
	for _, it := range e.items {
		v.Items = append(v.Items, revisionItem{it.Benefit.Code.Value(), benefitType(it.Benefit), it.Granted, it.Value})
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:16]), nil
}

func benefitType(b *benefitentity.Benefit) string {
	return string(b.ValueType) + "/" + string(b.AggregationStrategy) + "/" + string(b.Metering) + "/" + string(b.UsageReset) + "/" + string(b.UsageSource)
}
