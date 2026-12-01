package service

import (
	"context"
	"errors"
	"time"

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
	rules         subservice.AccessRules
}

func NewResolver(subscriptions subrepo.SubscriptionRepository, snapshots repository.SnapshotReader, companies CompanyFinder, rules subservice.AccessRules) *Resolver {
	return &Resolver{subscriptions: subscriptions, snapshots: snapshots, companies: companies, rules: rules}
}

// Source adalah hasil Resolver. Subscription nil = company tidak berlangganan. Akses none → ByBenefit
// kosong (semua benefit tidak granted); read_only tetap memuat benefit.
type Source struct {
	Subscription *subentity.Subscription
	Access       subservice.Access
	ByBenefit    map[string][]entity.SnapshotValue
}

func (r *Resolver) Resolve(ctx context.Context, companyID, solutionID string, now time.Time) (*Source, error) {
	src := &Source{Access: subservice.Access{Mode: subservice.AccessNone}, ByBenefit: map[string][]entity.SnapshotValue{}}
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
	return src, nil
}
