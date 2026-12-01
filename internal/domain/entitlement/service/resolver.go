package service

import (
	"context"
	"errors"
	"time"

	benefitentity "platform-service/internal/domain/benefit/entity"
	"platform-service/internal/domain/entitlement/entity"
	"platform-service/internal/domain/entitlement/repository"
	domainerr "platform-service/internal/domain/errors"
	orgentity "platform-service/internal/domain/organization/entity"
	subconstant "platform-service/internal/domain/subscription/constant"
	subentity "platform-service/internal/domain/subscription/entity"
	subrepo "platform-service/internal/domain/subscription/repository"
	subservice "platform-service/internal/domain/subscription/service"
)

// CompanyFinder memuat company (statusnya menentukan akses).
type CompanyFinder interface {
	FindByID(ctx context.Context, id string) (*orgentity.Company, error)
}

// Resolver mengumpulkan bahan perhitungan entitlement company untuk satu solution:
// subscription live, tingkat aksesnya, dan snapshot efektif per benefit.
type Resolver struct {
	subscriptions subrepo.SubscriptionRepository
	snapshots     repository.SnapshotReader
	companies     CompanyFinder
	overrides     repository.OverrideRepository
	rules         subservice.AccessRules
}

func NewResolver(subscriptions subrepo.SubscriptionRepository, snapshots repository.SnapshotReader, companies CompanyFinder, overrides repository.OverrideRepository, rules subservice.AccessRules) *Resolver {
	return &Resolver{subscriptions: subscriptions, snapshots: snapshots, companies: companies, overrides: overrides, rules: rules}
}

// Source adalah hasil Resolver. Subscription nil = company tidak berlangganan. Akses none → ByBenefit
// kosong (semua benefit tidak granted); read_only tetap memuat benefit.
type Source struct {
	Subscription *subentity.Subscription
	Access       subservice.Access
	ByBenefit    map[string][]entity.SnapshotValue
	// Overrides — override yang berlaku, per benefit. Kosong bila akses none.
	Overrides map[string]*entity.Override
}

// Entitlement menghitung hak efektif satu benefit: override bila ada, selain itu agregasi snapshot.
func (s *Source) Entitlement(b *benefitentity.Benefit) entity.Entitlement {
	if o, ok := s.Overrides[b.ID]; ok {
		return Calculate(b, []entity.SnapshotValue{{BenefitID: b.ID, Value: o.Value, Quantity: 1}})
	}
	return Calculate(b, s.ByBenefit[b.ID])
}

// NextChangeAt — perubahan hak berikutnya yang dijadwalkan waktu: tingkat akses atau berakhirnya override.
func (s *Source) NextChangeAt() *time.Time {
	next := s.Access.NextChangeAt
	for _, o := range s.Overrides {
		if o.ExpiresAt != nil && (next == nil || o.ExpiresAt.Before(*next)) {
			next = o.ExpiresAt
		}
	}
	return next
}

// Period — periode subscription (nil bila tidak berlangganan).
func (s *Source) Period() (start, end *time.Time) {
	if s.Subscription == nil {
		return nil, nil
	}
	return s.Subscription.CurrentPeriodStart, s.Subscription.CurrentPeriodEnd
}

func (r *Resolver) Resolve(ctx context.Context, companyID, solutionID string, now time.Time) (*Source, error) {
	src := &Source{Access: subservice.Access{Mode: subservice.AccessNone}, ByBenefit: map[string][]entity.SnapshotValue{}, Overrides: map[string]*entity.Override{}}
	sub, err := r.subscriptions.FindLive(ctx, companyID, solutionID)
	if err != nil {
		var de *domainerr.DomainError
		if errors.As(err, &de) && de.Code == subconstant.CodeSubscriptionNotFound {
			return src, nil
		}
		return nil, err
	}
	company, err := r.companies.FindByID(ctx, companyID)
	if err != nil {
		return nil, err
	}
	src.Subscription = sub
	src.Access = r.rules.Evaluate(sub, company.Status, now)
	if src.Access.Mode == subservice.AccessNone {
		return src, nil
	}

	values, err := r.snapshots.EffectiveSnapshots(ctx, sub.ID)
	if err != nil {
		return nil, err
	}
	for _, v := range values {
		src.ByBenefit[v.BenefitID] = append(src.ByBenefit[v.BenefitID], v)
	}
	overrides, err := r.overrides.List(ctx, companyID, solutionID)
	if err != nil {
		return nil, err
	}
	for _, o := range overrides {
		if o.ActiveAt(now) {
			src.Overrides[o.BenefitID] = o
		}
	}
	return src, nil
}
