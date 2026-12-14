package subscription

import (
	"context"
	"time"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	"platform-service/internal/app/principal"
	"platform-service/internal/app/usecase/authz"
	addonrepo "platform-service/internal/domain/addon/repository"
	authzservice "platform-service/internal/domain/authz/service"
	benefitrepo "platform-service/internal/domain/benefit/repository"
	entrepo "platform-service/internal/domain/entitlement/repository"
	domainerr "platform-service/internal/domain/errors"
	orgconstant "platform-service/internal/domain/organization/constant"
	orgrepo "platform-service/internal/domain/organization/repository"
	orgservice "platform-service/internal/domain/organization/service"
	planentity "platform-service/internal/domain/plan/entity"
	planrepo "platform-service/internal/domain/plan/repository"
	solutionrepo "platform-service/internal/domain/solution/repository"
	"platform-service/internal/domain/subscription/constant"
	"platform-service/internal/domain/subscription/entity"
	"platform-service/internal/domain/subscription/event"
	subrepo "platform-service/internal/domain/subscription/repository"
	subservice "platform-service/internal/domain/subscription/service"
	"platform-service/internal/domain/subscription/valueobject"
	usageservice "platform-service/internal/domain/usage/service"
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
	// CompanyAdmin memberi role turunan company_admin saat langganan dibuat.
	CompanyAdmin *authz.CompanyAdminGranter
	Lifecycle    *Lifecycle
	// Gate menentukan apakah company boleh memakai solution (langganan).
	Gate *subservice.Gate
	// Console menolak pengaturan gate pada solution console.
	Console authzservice.ConsoleSolution
	// Benefits, EffectiveSnapshots, dan Audit dipakai ApplyPlan.
	Benefits           benefitrepo.BenefitRepository
	EffectiveSnapshots entrepo.SnapshotReader
	Audit              port.AuditLog
	Trials             subrepo.TrialRepository
	Usage              *usageservice.CurrentUsage
	Overrides          entrepo.OverrideRepository
	// Branches mengaktifkan cabang solution ber-batas cabang (entitlement.BranchGuard).
	Branches BranchFiller
}

// BranchFiller mengaktifkan cabang tertua sampai batas paket di solution ber-batas cabang. Dipanggil di
// dalam transaksi; solution yang tidak membatasi cabang dilewati.
type BranchFiller interface {
	// Fill — langganan baru company.
	Fill(ctx context.Context, companyID, solutionID string) error
	// FillSolution — solution mulai membatasi cabang (access_mode menjadi subscription).
	FillSolution(ctx context.Context, solutionID string) error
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
		access:    orgservice.NewAccessPolicy(deps.Members, deps.Companies, deps.Gate),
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
	customPrice, err := priceParam(req.CustomPrice)
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	var s *entity.Subscription
	err = uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		if err := uc.lockForCreate(ctx, companyID); err != nil {
			return err
		}
		plan, terms, err := uc.planTerms(ctx, req.PlanID, req.Cycle)
		if err != nil {
			return err
		}
		s, err = uc.create(ctx, entity.NewSubscriptionParams{
			CompanyID: companyID, Plan: terms, Status: req.Status, PeriodStart: req.CurrentPeriodStart, PeriodEnd: req.CurrentPeriodEnd,
			TrialEndsAt: req.TrialEndsAt, TrialDays: plan.TrialDays, ConvertAfterTrial: req.ConvertAfterTrial,
			AutoRenew: req.AutoRenew, CustomPrice: customPrice, Note: req.Note,
		}, now)
		return err
	})
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	return uc.get(ctx, s.ID)
}

// lockForCreate mengunci role company_admin (lihat GrantForSubscription) lalu company, dan memastikan
// company aktif, sehingga tidak disuspend / ditutup di antara pemeriksaan dan penyimpanan.
func (uc *SubscriptionUseCase) lockForCreate(ctx context.Context, companyID string) error {
	if _, err := uc.deps.CompanyAdmin.LockCompanyAdminRole(ctx); err != nil {
		return err
	}
	if err := uc.deps.Companies.Lock(ctx, companyID); err != nil {
		return err
	}
	return uc.ensureCompanyActive(ctx, companyID)
}

// create menyimpan subscription baru beserta trial, snapshot, role turunan company_admin, dan event.
// Panggil setelah lockForCreate.
func (uc *SubscriptionUseCase) create(ctx context.Context, p entity.NewSubscriptionParams, now time.Time) (*entity.Subscription, error) {
	return uc.createWith(ctx, p, now, true)
}

// createWith — create; fill = false bila pemanggil sendiri yang memilih cabang aktif (impor).
func (uc *SubscriptionUseCase) createWith(ctx context.Context, p entity.NewSubscriptionParams, now time.Time, fill bool) (*entity.Subscription, error) {
	s, err := entity.NewSubscription(p, now)
	if err != nil {
		return nil, err
	}
	if err := uc.deps.Subscriptions.Save(ctx, s); err != nil {
		return nil, err
	}
	if s.TrialEndsAt != nil {
		if err := uc.deps.Trials.Record(ctx, s.CompanyID, s.SolutionID, s.ID); err != nil {
			return nil, err
		}
	}
	if err := uc.replacePlanSnapshots(ctx, s, now); err != nil {
		return nil, err
	}
	if err := uc.deps.CompanyAdmin.GrantForSubscription(ctx, s.CompanyID, s.SolutionID, now); err != nil {
		return nil, err
	}
	if fill {
		if err := uc.deps.Branches.Fill(ctx, s.CompanyID, s.SolutionID); err != nil {
			return nil, err
		}
	}
	return s, uc.deps.Outbox.Append(ctx,
		subscriptionEvent(event.TypeSubscriptionCreated, s, "", ""),
		entitlementChanged(s, "subscription_created", now))
}

// AutoSubscribe memasang plan default bila solution ber-gate mengaktifkannya dan company belum pernah
// berlangganan. Dipanggil saat company membuka solution. Keadaan yang berubah bersamaan bukan kesalahan.
func (uc *SubscriptionUseCase) AutoSubscribe(ctx context.Context, companyID, solutionID string) error {
	planID, err := uc.deps.Subscriptions.AutoSubscribePlan(ctx, companyID, solutionID)
	if err != nil || planID == "" {
		return err
	}
	now := uc.now()
	err = uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		if err := uc.lockForCreate(ctx, companyID); err != nil {
			return err
		}
		// Diperiksa ulang di bawah kunci company.
		planID, err := uc.deps.Subscriptions.AutoSubscribePlan(ctx, companyID, solutionID)
		if err != nil || planID == "" {
			return err
		}
		_, terms, err := uc.planTerms(ctx, planID, "")
		if err != nil {
			return err
		}
		_, err = uc.create(ctx, entity.NewSubscriptionParams{CompanyID: companyID, Plan: terms}, now)
		return err
	})
	for _, code := range []domainerr.Code{constant.CodeSubscriptionCompanyInactive, constant.CodeSubscriptionPlanUnavailable, constant.CodeSubscriptionAlreadyLive} {
		if isDomainCode(err, code) {
			return nil
		}
	}
	return err
}

// ListAll menampilkan subscription lintas company.
//
// Required — auth: user (platform admin) | scope: -
func (uc *SubscriptionUseCase) ListAll(ctx context.Context, req dto.ListAllSubscriptionQuery) ([]dto.SubscriptionResponse, dto.Meta, error) {
	items, meta, err := uc.deps.Query.ListSubscriptions(ctx, port.SubscriptionListReadQuery{
		CompanyID: req.CompanyID, SolutionID: req.SolutionID, PlanID: req.PlanID, Status: req.Status, Search: req.Search, PaginationParams: req.PaginationParams,
	})
	if err != nil {
		return nil, dto.Meta{}, mapSubscriptionDomainError(err)
	}
	out := make([]dto.SubscriptionResponse, 0, len(items))
	for _, it := range items {
		out = append(out, toSubscriptionResponse(it, true))
	}
	return out, meta, nil
}

// List menampilkan subscription company. Token service hanya melihat subscription solution miliknya.
//
// Required — auth: user (platform admin / member dengan tid) atau service | scope: entitlements:read
func (uc *SubscriptionUseCase) List(ctx context.Context, actor *principal.Principal, companyID string, req dto.ListSubscriptionQuery) ([]dto.SubscriptionResponse, dto.Meta, error) {
	if err := uc.access.EnsureCanAccess(ctx, accessorOf(actor).WithoutGate(), companyID); err != nil {
		return nil, dto.Meta{}, mapSubscriptionDomainError(err)
	}
	if _, err := uc.deps.Companies.FindByID(ctx, companyID); err != nil {
		return nil, dto.Meta{}, mapSubscriptionDomainError(err)
	}
	q := port.SubscriptionListReadQuery{CompanyID: &companyID, Status: req.Status, PaginationParams: req.PaginationParams}
	if actor.IsService() {
		q.SolutionID = &actor.SolutionID
	}
	items, meta, err := uc.deps.Query.ListSubscriptions(ctx, q)
	if err != nil {
		return nil, dto.Meta{}, mapSubscriptionDomainError(err)
	}
	out := make([]dto.SubscriptionResponse, 0, len(items))
	for _, it := range items {
		out = append(out, toSubscriptionResponse(it, isPlatformAdmin(actor)))
	}
	return out, meta, nil
}

// Get menampilkan satu subscription. Yang tidak boleh diakses dilaporkan 404.
//
// Required — auth: user (platform admin / member dengan cid) atau service | scope: entitlements:read
func (uc *SubscriptionUseCase) Get(ctx context.Context, actor *principal.Principal, subscriptionID string) (*dto.SubscriptionResponse, error) {
	s, err := uc.accessibleSubscription(ctx, actor, subscriptionID)
	if err != nil {
		return nil, err
	}
	item, err := uc.deps.Query.GetSubscription(ctx, s.ID)
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	resp := toSubscriptionResponse(*item, isPlatformAdmin(actor))
	return &resp, nil
}

// ChangePlan mengganti plan dan/atau siklus: sekarang, atau di akhir periode. Tanpa effective, perubahan
// yang mengurangi hak dijadwalkan dan selain itu langsung berlaku. Saat trial selalu langsung. Ditolak
// bila pemakaian tidak muat, kecuali force.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *SubscriptionUseCase) ChangePlan(ctx context.Context, subscriptionID string, req dto.ChangePlanRequest) (*dto.SubscriptionResponse, error) {
	now := uc.now()
	err := uc.withSubscription(ctx, subscriptionID, func(ctx context.Context, s *entity.Subscription) error {
		return uc.changePlan(ctx, s, req, now)
	})
	return uc.result(ctx, subscriptionID, err)
}

// changePlan menerapkan ganti plan pada subscription yang sudah dikunci.
func (uc *SubscriptionUseCase) changePlan(ctx context.Context, s *entity.Subscription, req dto.ChangePlanRequest, now time.Time) error {
	if req.Cycle == "" && req.PlanID == s.PlanID && s.Status.IsLive() && !s.IsTrialing() {
		return domainerr.New(constant.CodeSubscriptionSamePlan)
	}
	_, terms, err := uc.planTerms(ctx, req.PlanID, req.Cycle)
	if err != nil {
		return err
	}
	if err := s.EnsurePlanChangeable(terms); err != nil {
		return err
	}
	reductions, err := uc.planReductions(ctx, s, terms.PlanID, now)
	if err != nil {
		return err
	}
	schedule := req.Effective == dto.EffectivePeriodEnd
	if req.Effective == "" {
		schedule = len(reductions) > 0 && s.Status == valueobject.StatusActive
	}
	if !req.Force {
		if err := uc.ensureUsageFits(ctx, s, reductions, schedule, now); err != nil {
			return err
		}
	}
	if schedule {
		if err := s.SchedulePlan(terms, now); err != nil {
			return err
		}
		return uc.saveUpdated(ctx, s)
	}
	previousPlan, previousStatus := s.PlanID, s.Status
	if err := s.ChangePlan(terms, now); err != nil {
		return err
	}
	if err := uc.deps.Subscriptions.Save(ctx, s); err != nil {
		return err
	}
	if err := uc.replacePlanSnapshots(ctx, s, now); err != nil {
		return err
	}
	return uc.deps.Outbox.Append(ctx, changeEvents(s, previousPlan, previousStatus, false, "plan_changed", now)...)
}

// CancelScheduledChange membatalkan perubahan plan terjadwal.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *SubscriptionUseCase) CancelScheduledChange(ctx context.Context, subscriptionID string) (*dto.SubscriptionResponse, error) {
	err := uc.withSubscription(ctx, subscriptionID, func(ctx context.Context, s *entity.Subscription) error {
		if err := s.CancelScheduledChange(uc.now()); err != nil {
			return err
		}
		return uc.saveUpdated(ctx, s)
	})
	return uc.result(ctx, subscriptionID, err)
}

// Cancel membatalkan subscription live, seketika atau di akhir periode. Snapshot dipertahankan sebagai histori.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *SubscriptionUseCase) Cancel(ctx context.Context, subscriptionID string, req dto.CancelSubscriptionRequest) (*dto.SubscriptionResponse, error) {
	now := uc.now()
	err := uc.withSubscription(ctx, subscriptionID, func(ctx context.Context, s *entity.Subscription) error {
		if req.AtPeriodEnd {
			if err := s.CancelAtEnd(now); err != nil {
				return err
			}
			return uc.saveUpdated(ctx, s)
		}
		previousStatus := s.Status
		if err := s.Cancel(now); err != nil {
			return err
		}
		if err := uc.deps.Subscriptions.Save(ctx, s); err != nil {
			return err
		}
		return uc.deps.Outbox.Append(ctx, changeEvents(s, s.PlanID, previousStatus, false, "subscription_canceled", now)...)
	})
	return uc.result(ctx, subscriptionID, err)
}

// Reactivate mencabut pembatalan terjadwal, atau melanjutkan subscription past_due. Yang sudah berakhir
// tidak dihidupkan lagi; buat subscription baru.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *SubscriptionUseCase) Reactivate(ctx context.Context, subscriptionID string) (*dto.SubscriptionResponse, error) {
	now := uc.now()
	err := uc.withSubscription(ctx, subscriptionID, func(ctx context.Context, s *entity.Subscription) error {
		c, err := uc.currentCycle(ctx, s)
		if err != nil {
			return err
		}
		previousStatus := s.Status
		renewed, err := s.Reactivate(c.Months, now)
		if err != nil {
			return err
		}
		if !renewed {
			return uc.saveUpdated(ctx, s)
		}
		if err := uc.deps.Subscriptions.Save(ctx, s); err != nil {
			return err
		}
		if err := uc.deps.Lifecycle.refreshSnapshots(ctx, s, now); err != nil {
			return err
		}
		return uc.deps.Outbox.Append(ctx, changeEvents(s, s.PlanID, previousStatus, true, "subscription_reactivated", now)...)
	})
	return uc.result(ctx, subscriptionID, err)
}

// Update mengubah ketentuan subscription live: perpanjangan otomatis, akhir periode / trial, harga khusus,
// dan catatan internal.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *SubscriptionUseCase) Update(ctx context.Context, subscriptionID string, req dto.UpdateSubscriptionRequest) (*dto.SubscriptionResponse, error) {
	price, err := priceParam(req.CustomPrice)
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	now := uc.now()
	err = uc.withSubscription(ctx, subscriptionID, func(ctx context.Context, s *entity.Subscription) error {
		c, err := uc.currentCycle(ctx, s)
		if err != nil {
			return err
		}
		previousStatus := s.Status
		if err := s.Edit(entity.EditParams{
			AutoRenew: req.AutoRenew, PeriodEnd: req.CurrentPeriodEnd, TrialEndsAt: req.TrialEndsAt, CustomPrice: price,
			ClearCustomPrice: isJSONNull(req.CustomPrice), PlanPrice: c.Price, Note: req.Note,
		}, now); err != nil {
			return err
		}
		if err := uc.deps.Subscriptions.Save(ctx, s); err != nil {
			return err
		}
		return uc.deps.Outbox.Append(ctx, changeEvents(s, s.PlanID, previousStatus, false, "subscription_updated", now)...)
	})
	return uc.result(ctx, subscriptionID, err)
}

// UpdateAddon mengubah jumlah add-on dan menyalin ulang benefitnya.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *SubscriptionUseCase) UpdateAddon(ctx context.Context, subscriptionID, subscriptionAddonID string, req dto.UpdateSubscriptionAddonRequest) (*dto.SubscriptionAddonResponse, error) {
	now := uc.now()
	return uc.changeAddon(ctx, subscriptionID, subscriptionAddonID, event.TypeSubscriptionAddonUpdated, "addon_updated", func(ctx context.Context, a *entity.SubscriptionAddon) error {
		if err := a.SetQuantity(req.Quantity, now); err != nil {
			return err
		}
		rows, err := uc.snapshots.ForAddon(ctx, a, now)
		if err != nil {
			return err
		}
		return uc.deps.Snapshots.ReplaceAddonSnapshots(ctx, a.ID, rows)
	})
}

// RemoveAddon melepas add-on beserta snapshot benefitnya.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *SubscriptionUseCase) RemoveAddon(ctx context.Context, subscriptionID, subscriptionAddonID string) (*dto.SubscriptionAddonResponse, error) {
	now := uc.now()
	return uc.changeAddon(ctx, subscriptionID, subscriptionAddonID, event.TypeSubscriptionAddonRemoved, "addon_removed", func(ctx context.Context, a *entity.SubscriptionAddon) error {
		if err := a.Remove(now); err != nil {
			return err
		}
		return uc.deps.Snapshots.ReplaceAddonSnapshots(ctx, a.ID, nil)
	})
}

func (uc *SubscriptionUseCase) changeAddon(ctx context.Context, subscriptionID, subscriptionAddonID, eventType, reason string, fn func(ctx context.Context, a *entity.SubscriptionAddon) error) (*dto.SubscriptionAddonResponse, error) {
	err := uc.withSubscription(ctx, subscriptionID, func(ctx context.Context, s *entity.Subscription) error {
		if !s.Status.IsLive() {
			return domainerr.New(constant.CodeSubscriptionNotLive)
		}
		a, err := uc.deps.SubscriptionAddons.FindByID(ctx, s.ID, subscriptionAddonID)
		if err != nil {
			return err
		}
		if err := fn(ctx, a); err != nil {
			return err
		}
		if err := uc.deps.SubscriptionAddons.Save(ctx, a); err != nil {
			return err
		}
		return uc.deps.Outbox.Append(ctx, subscriptionAddonEvent(eventType, s, a), entitlementChanged(s, reason, uc.now()))
	})
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	item, err := uc.deps.Query.GetSubscriptionAddon(ctx, subscriptionAddonID)
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	resp := toSubscriptionAddonResponse(*item)
	return &resp, nil
}

// saveUpdated menyimpan perubahan jadwal / ketentuan yang tidak mengubah status dan plan.
func (uc *SubscriptionUseCase) saveUpdated(ctx context.Context, s *entity.Subscription) error {
	if err := uc.deps.Subscriptions.Save(ctx, s); err != nil {
		return err
	}
	return uc.deps.Outbox.Append(ctx, changeEvents(s, s.PlanID, s.Status, false, "schedule_changed", uc.now())...)
}

func (uc *SubscriptionUseCase) result(ctx context.Context, id string, err error) (*dto.SubscriptionResponse, error) {
	if err != nil {
		return nil, mapSubscriptionDomainError(err)
	}
	return uc.get(ctx, id)
}

// currentCycle memuat siklus subscription saat ini (boleh sudah nonaktif).
func (uc *SubscriptionUseCase) currentCycle(ctx context.Context, s *entity.Subscription) (planentity.Cycle, error) {
	if !s.Status.IsLive() {
		return planentity.Cycle{}, domainerr.New(constant.CodeSubscriptionNotLive)
	}
	p, err := uc.deps.Plans.FindByID(ctx, s.PlanID)
	if err != nil {
		return planentity.Cycle{}, err
	}
	c, _ := p.CycleByID(s.CycleID)
	return c, nil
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
			subscriptionAddonEvent(event.TypeSubscriptionAddonAdded, s, sa),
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
	if err := uc.access.EnsureCanAccess(ctx, accessorOf(actor).WithoutGate(), s.CompanyID); err != nil {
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
func (uc *SubscriptionUseCase) planTerms(ctx context.Context, planID, cycle string) (*planentity.Plan, entity.PlanTerms, error) {
	unavailable := domainerr.New(constant.CodeSubscriptionPlanUnavailable)
	p, err := uc.deps.Plans.FindByIDForShare(ctx, planID)
	if err != nil || !p.IsActive {
		return nil, entity.PlanTerms{}, unavailable
	}
	sol, err := uc.deps.Solutions.FindByID(ctx, p.SolutionID)
	if err != nil || !sol.IsActive() {
		return nil, entity.PlanTerms{}, unavailable
	}
	c, ok := p.ActiveCycle(cycle)
	if !ok {
		return nil, entity.PlanTerms{}, domainerr.New(constant.CodeSubscriptionCycleUnavailable)
	}
	return p, termsOf(p, c), nil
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
	resp := toSubscriptionResponse(*item, true)
	return &resp, nil
}
