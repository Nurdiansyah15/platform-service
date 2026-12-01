package subscription

import (
	"context"
	"time"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	"platform-service/internal/app/principal"
	"platform-service/internal/app/usecase/authz"
	addonrepo "platform-service/internal/domain/addon/repository"
	benefitrepo "platform-service/internal/domain/benefit/repository"
	entrepo "platform-service/internal/domain/entitlement/repository"
	domainerr "platform-service/internal/domain/errors"
	orgconstant "platform-service/internal/domain/organization/constant"
	orgrepo "platform-service/internal/domain/organization/repository"
	orgservice "platform-service/internal/domain/organization/service"
	planrepo "platform-service/internal/domain/plan/repository"
	solutionrepo "platform-service/internal/domain/solution/repository"
	"platform-service/internal/domain/subscription/constant"
	"platform-service/internal/domain/subscription/entity"
	"platform-service/internal/domain/subscription/event"
	subrepo "platform-service/internal/domain/subscription/repository"
	subservice "platform-service/internal/domain/subscription/service"
)

type SubscriptionDeps struct {
	Tx                 port.Transactor
	Outbox             port.EventOutbox
	Subscriptions      subrepo.SubscriptionRepository
	SubscriptionAddons subrepo.SubscriptionAddonRepository
	Snapshots          subrepo.SnapshotRepository
	BenefitValues      subservice.BenefitValueSource
	Companies          orgrepo.CompanyRepository
	Members            orgrepo.CompanyMemberRepository
	Plans              planrepo.PlanRepository
	Addons             addonrepo.AddonRepository
	Solutions          solutionrepo.SolutionRepository
	Query              port.SubscriptionQueryReadModel
	// CompanyAdmin dipakai saat GATE-SUBSCRIPTION aktif (lihat Create).
	CompanyAdmin *authz.CompanyAdminGranter
	// Benefits, EffectiveSnapshots, dan Audit dipakai ApplyPlan.
	Benefits           benefitrepo.BenefitRepository
	EffectiveSnapshots entrepo.SnapshotReader
	Audit              port.AuditLog
}

type SubscriptionUseCase struct {
	deps      SubscriptionDeps
	access    *orgservice.AccessPolicy
	snapshots *subservice.SnapshotBuilder
	now       func() time.Time
}

func NewSubscriptionUseCase(deps SubscriptionDeps) *SubscriptionUseCase {
	return &SubscriptionUseCase{
		deps:      deps,
		access:    orgservice.NewAccessPolicy(deps.Members, deps.Companies, deps.Subscriptions),
		snapshots: subservice.NewSnapshotBuilder(deps.BenefitValues),
		now:       time.Now,
	}
}

// Create membuat subscription company ke plan dan membekukan benefit plan ke snapshot.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *SubscriptionUseCase) Create(ctx context.Context, companyID string, req dto.CreateSubscriptionRequest) (*dto.SubscriptionResponse, error) {
	if err := uc.ensureCompanyActive(ctx, companyID); err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	now := uc.now()
	periodStart := now
	if req.CurrentPeriodStart != nil {
		periodStart = *req.CurrentPeriodStart
	}
	var s *entity.Subscription
	err := uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		// Dikunci agar company tidak disuspend / ditutup di antara pemeriksaan dan penyimpanan.
		if err := uc.deps.Companies.Lock(ctx, companyID); err != nil {
			return err
		}
		if err := uc.ensureCompanyActive(ctx, companyID); err != nil {
			return err
		}
		terms, err := uc.planTerms(ctx, req.PlanID, req.Cycle)
		if err != nil {
			return err
		}
		if s, err = entity.NewSubscription(companyID, terms, req.Status, periodStart, now); err != nil {
			return err
		}
		if err := uc.deps.Subscriptions.Save(ctx, s); err != nil {
			return err
		}
		if err := uc.replacePlanSnapshots(ctx, s, now); err != nil {
			return err
		}
		// GATE-SUBSCRIPTION (nonaktif sementara): company_admin menerima role turunan solution.
		// if err := uc.deps.CompanyAdmin.GrantForSubscription(ctx, s.CompanyID, s.SolutionID, now); err != nil {
		// 	return err
		// }
		return uc.deps.Outbox.Append(ctx,
			subscriptionEvent(event.TypeSubscriptionCreated, s, "", ""),
			entitlementChanged(s, "subscription_created", now))
	})
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	return uc.get(ctx, s.ID)
}

// List menampilkan subscription company. Token service hanya melihat subscription solution miliknya.
//
// Required — auth: user (platform admin / member dengan tid) atau service | scope: entitlements:read
func (uc *SubscriptionUseCase) List(ctx context.Context, actor *principal.Principal, companyID string, req dto.ListSubscriptionQuery) ([]dto.SubscriptionResponse, dto.Meta, error) {
	if err := uc.access.EnsureCanAccess(ctx, accessorOf(actor), companyID); err != nil {
		return nil, dto.Meta{}, mapSubscriptionDomainError(err)
	}
	if _, err := uc.deps.Companies.FindByID(ctx, companyID); err != nil {
		return nil, dto.Meta{}, mapSubscriptionDomainError(err)
	}
	q := port.SubscriptionListReadQuery{CompanyID: companyID, Status: req.Status, PaginationParams: req.PaginationParams}
	if actor.IsService() {
		q.SolutionID = &actor.SolutionID
	}
	items, meta, err := uc.deps.Query.ListSubscriptions(ctx, q)
	if err != nil {
		return nil, dto.Meta{}, mapSubscriptionDomainError(err)
	}
	out := make([]dto.SubscriptionResponse, 0, len(items))
	for _, it := range items {
		out = append(out, toSubscriptionResponse(it))
	}
	return out, meta, nil
}

// ChangePlan mengganti plan subscription live dan mengganti snapshot benefit plan.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *SubscriptionUseCase) ChangePlan(ctx context.Context, subscriptionID string, req dto.ChangePlanRequest) (*dto.SubscriptionResponse, error) {
	now := uc.now()
	err := uc.withSubscription(ctx, subscriptionID, func(ctx context.Context, s *entity.Subscription) error {
		if req.Cycle == "" && req.PlanID == s.PlanID && s.Status.IsLive() {
			return domainerr.New(constant.CodeSubscriptionSamePlan)
		}
		terms, err := uc.planTerms(ctx, req.PlanID, req.Cycle)
		if err != nil {
			return err
		}
		previousPlan := s.PlanID
		if err := s.ChangePlan(terms, now); err != nil {
			return err
		}
		if err := uc.deps.Subscriptions.Save(ctx, s); err != nil {
			return err
		}
		if err := uc.replacePlanSnapshots(ctx, s, now); err != nil {
			return err
		}
		return uc.deps.Outbox.Append(ctx,
			subscriptionEvent(event.TypeSubscriptionPlanChanged, s, previousPlan, ""),
			entitlementChanged(s, "plan_changed", now))
	})
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	return uc.get(ctx, subscriptionID)
}

// Cancel membatalkan subscription live. Snapshot dipertahankan sebagai histori.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *SubscriptionUseCase) Cancel(ctx context.Context, subscriptionID string) (*dto.SubscriptionResponse, error) {
	now := uc.now()
	err := uc.withSubscription(ctx, subscriptionID, func(ctx context.Context, s *entity.Subscription) error {
		previousStatus := s.Status.String()
		if err := s.Cancel(now); err != nil {
			return err
		}
		if err := uc.deps.Subscriptions.Save(ctx, s); err != nil {
			return err
		}
		return uc.deps.Outbox.Append(ctx,
			subscriptionEvent(event.TypeSubscriptionStatusChanged, s, "", previousStatus),
			entitlementChanged(s, "subscription_canceled", now))
	})
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	return uc.get(ctx, subscriptionID)
}

// ListAddons menampilkan add-on subscription. Subscription yang tidak boleh diakses dilaporkan 404.
//
// Required — auth: user (platform admin / member dengan tid) atau service | scope: entitlements:read
func (uc *SubscriptionUseCase) ListAddons(ctx context.Context, actor *principal.Principal, subscriptionID string) ([]dto.SubscriptionAddonResponse, error) {
	s, err := uc.accessibleSubscription(ctx, actor, subscriptionID)
	if err != nil {
		return nil, err
	}
	items, err := uc.deps.Query.ListSubscriptionAddons(ctx, s.ID)
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	out := make([]dto.SubscriptionAddonResponse, 0, len(items))
	for _, it := range items {
		out = append(out, toSubscriptionAddonResponse(it))
	}
	return out, nil
}

// AddAddon memasang add-on ke subscription live dan membekukan benefit add-on ke snapshot.
// Add-on yang pernah dibatalkan diaktifkan ulang.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *SubscriptionUseCase) AddAddon(ctx context.Context, subscriptionID string, req dto.AddSubscriptionAddonRequest) (*dto.SubscriptionAddonResponse, error) {
	quantity := 1
	if req.Quantity != nil {
		quantity = *req.Quantity
	}
	now := uc.now()

	var sa *entity.SubscriptionAddon
	err := uc.withSubscription(ctx, subscriptionID, func(ctx context.Context, s *entity.Subscription) error {
		terms, err := uc.addonTerms(ctx, req.AddonID)
		if err != nil {
			return err
		}
		existing, err := uc.deps.SubscriptionAddons.Find(ctx, s.ID, terms.AddonID)
		switch {
		case err == nil:
			if !s.Status.IsLive() {
				return domainerr.New(constant.CodeSubscriptionNotLive)
			}
			if err := existing.Reactivate(terms, quantity, now); err != nil {
				return err
			}
			sa = existing
		case isDomainCode(err, constant.CodeSubscriptionAddonNotFound):
			if sa, err = s.AttachAddon(terms, quantity, now); err != nil {
				return err
			}
		default:
			return err
		}
		if err := uc.deps.SubscriptionAddons.Save(ctx, sa); err != nil {
			return err
		}
		rows, err := uc.snapshots.ForAddon(ctx, sa, now)
		if err != nil {
			return err
		}
		if err := uc.deps.Snapshots.ReplaceAddonSnapshots(ctx, sa.ID, rows); err != nil {
			return err
		}
		return uc.deps.Outbox.Append(ctx,
			subscriptionAddonEvent(s, sa),
			entitlementChanged(s, "addon_added", now))
	})
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}

	item, err := uc.deps.Query.GetSubscriptionAddon(ctx, sa.ID)
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	resp := toSubscriptionAddonResponse(*item)
	return &resp, nil
}

// withSubscription menjalankan fn dalam transaksi dengan subscription terkunci. Semua perubahan
// subscription wajib lewat sini: memuat di luar transaksi lalu menyimpan akan menimpa perubahan yang
// bersamaan (mis. menghidupkan lagi subscription yang baru dibatalkan).
func (uc *SubscriptionUseCase) withSubscription(ctx context.Context, id string, fn func(ctx context.Context, s *entity.Subscription) error) error {
	return uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		s, err := uc.deps.Subscriptions.FindByIDForUpdate(ctx, id)
		if err != nil {
			return err
		}
		return fn(ctx, s)
	})
}

func (uc *SubscriptionUseCase) ensureCompanyActive(ctx context.Context, companyID string) error {
	company, err := uc.deps.Companies.FindByID(ctx, companyID)
	if err != nil {
		return err
	}
	if !company.IsActive() {
		return domainerr.New(constant.CodeSubscriptionCompanyInactive)
	}
	return nil
}

// accessibleSubscription memuat subscription lalu memeriksa akses ke company pemiliknya.
// Akses ditolak / solution lain (token service) dilaporkan 404.
func (uc *SubscriptionUseCase) accessibleSubscription(ctx context.Context, actor *principal.Principal, id string) (*entity.Subscription, error) {
	s, err := uc.deps.Subscriptions.FindByID(ctx, id)
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	notFound := mapSubscriptionDomainError(domainerr.New(constant.CodeSubscriptionNotFound))
	if actor.IsService() && actor.SolutionID != s.SolutionID {
		return nil, notFound
	}
	if err := uc.access.EnsureCanAccess(ctx, accessorOf(actor), s.CompanyID); err != nil {
		if isDomainCode(err, orgconstant.CodeCompanyAccessDenied) {
			return nil, notFound
		}
		return nil, mapSubscriptionDomainError(err)
	}
	return s, nil
}

func (uc *SubscriptionUseCase) replacePlanSnapshots(ctx context.Context, s *entity.Subscription, now time.Time) error {
	rows, err := uc.snapshots.ForPlan(ctx, s, now)
	if err != nil {
		return err
	}
	return uc.deps.Snapshots.ReplacePlanSnapshots(ctx, s.ID, rows)
}

// planTerms — plan harus ada, aktif, dan solution-nya aktif. cycle kosong → siklus aktif terpendek.
// Plan ditahan (FOR SHARE) sampai transaksi selesai agar tidak diarsipkan bersamaan.
func (uc *SubscriptionUseCase) planTerms(ctx context.Context, planID, cycle string) (entity.PlanTerms, error) {
	unavailable := domainerr.New(constant.CodeSubscriptionPlanUnavailable)
	p, err := uc.deps.Plans.FindByIDForShare(ctx, planID)
	if err != nil || !p.IsActive {
		return entity.PlanTerms{}, unavailable
	}
	sol, err := uc.deps.Solutions.FindByID(ctx, p.SolutionID)
	if err != nil || !sol.IsActive() {
		return entity.PlanTerms{}, unavailable
	}
	c, ok := p.ActiveCycle(cycle)
	if !ok {
		return entity.PlanTerms{}, domainerr.New(constant.CodeSubscriptionCycleUnavailable)
	}
	return entity.PlanTerms{PlanID: p.ID, SolutionID: p.SolutionID, CycleCode: c.Code, Months: c.Months, Price: c.Price, Currency: p.Currency}, nil
}

// addonTerms — add-on harus ada dan aktif (kecocokan solution dicek entity).
func (uc *SubscriptionUseCase) addonTerms(ctx context.Context, addonID string) (entity.AddonTerms, error) {
	a, err := uc.deps.Addons.FindByIDForShare(ctx, addonID)
	if err != nil || !a.IsActive {
		return entity.AddonTerms{}, domainerr.New(constant.CodeSubscriptionAddonUnavailable)
	}
	return entity.AddonTerms{AddonID: a.ID, SolutionID: a.SolutionID, Price: a.Price, Currency: a.Currency}, nil
}

func (uc *SubscriptionUseCase) get(ctx context.Context, id string) (*dto.SubscriptionResponse, error) {
	item, err := uc.deps.Query.GetSubscription(ctx, id)
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	resp := toSubscriptionResponse(*item)
	return &resp, nil
}
