package subscription

import (
	"context"
	"errors"
	"time"

	"platform-service/internal/app/port"
	authzconstant "platform-service/internal/domain/authz/constant"
	authzentity "platform-service/internal/domain/authz/entity"
	authzrepo "platform-service/internal/domain/authz/repository"
	authzservice "platform-service/internal/domain/authz/service"
	entrepo "platform-service/internal/domain/entitlement/repository"
	orgvo "platform-service/internal/domain/organization/valueobject"
	planentity "platform-service/internal/domain/plan/entity"
	planrepo "platform-service/internal/domain/plan/repository"
	solutionrepo "platform-service/internal/domain/solution/repository"
	solutionservice "platform-service/internal/domain/solution/service"
	"platform-service/internal/domain/subscription/entity"
	"platform-service/internal/domain/subscription/event"
	subrepo "platform-service/internal/domain/subscription/repository"
	subservice "platform-service/internal/domain/subscription/service"
	"platform-service/internal/domain/subscription/valueobject"
	userrepo "platform-service/internal/domain/user/repository"
)

// trialReminderDays — pemberitahuan sebelum trial berakhir, dari yang terjauh.
var trialReminderDays = []int{7, 1}

const day = 24 * time.Hour

type LifecycleDeps struct {
	Tx                 port.Transactor
	Outbox             port.EventOutbox
	Subscriptions      subrepo.SubscriptionRepository
	SubscriptionAddons subrepo.SubscriptionAddonRepository
	Snapshots          subrepo.SnapshotRepository
	BenefitValues      subservice.BenefitValueSource
	Trials             subrepo.TrialRepository
	Plans              planrepo.PlanRepository
	Rules              subservice.AccessRules
	Overrides          entrepo.OverrideRepository
	// Berikut hanya untuk RemindTrials.
	Mail       port.MailQueue
	Grants     authzrepo.PermissionGrantReader
	Users      userrepo.UserRepository
	Solutions  solutionrepo.SolutionRepository
	Console    *solutionservice.ConsoleLocator
	ConsoleURL string
	Locale     string
}

// Lifecycle menjalankan perubahan subscription yang dipicu waktu (worker) dan status company.
type Lifecycle struct {
	deps      LifecycleDeps
	snapshots *subservice.SnapshotBuilder
}

func NewLifecycle(deps LifecycleDeps) *Lifecycle {
	return &Lifecycle{deps: deps, snapshots: subservice.NewSnapshotBuilder(deps.BenefitValues)}
}

// RunDue memproses semua subscription yang jatuh tempo, satu transaksi per subscription. Aman dijalankan
// beberapa replika. Subscription yang gagal dilewati sampai siklus berikutnya agar tidak menahan yang lain.
func (l *Lifecycle) RunDue(ctx context.Context, now time.Time) (int, error) {
	var (
		done   int
		failed []string
		errs   []error
	)
	for ctx.Err() == nil {
		var s *entity.Subscription
		s = nil
		err := l.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
			var err error
			s, err = l.deps.Subscriptions.ClaimDue(ctx, now, now.Add(-l.deps.Rules.ReadOnly), failed)
			if err != nil || s == nil {
				return err
			}
			return l.advance(ctx, s, now)
		})
		switch {
		case s == nil:
			return done, errors.Join(append(errs, err)...)
		case err != nil:
			failed, errs = append(failed, s.ID), append(errs, err)
		default:
			done++
		}
	}
	return done, errors.Join(append(errs, ctx.Err())...)
}

// advance membawa subscription ke keadaan yang seharusnya pada now, termasuk beberapa periode sekaligus
// bila worker sempat mati. Event ditulis sekali untuk hasil akhirnya.
func (l *Lifecycle) advance(ctx context.Context, s *entity.Subscription, now time.Time) error {
	previousStatus, previousPlan := s.Status, s.PlanID
	renewed := false
	for s.Due(now) {
		next, err := l.step(ctx, s, now)
		if err != nil {
			return err
		}
		renewed = renewed || next
		if !next && s.Status == valueobject.StatusPastDue {
			break
		}
	}
	if renewed && s.Status.IsLive() {
		if err := l.refreshSnapshots(ctx, s, now); err != nil {
			return err
		}
	}
	s.UpdatedAt = now.UTC()
	if err := l.deps.Subscriptions.Save(ctx, s); err != nil {
		return err
	}
	return l.deps.Outbox.Append(ctx, changeEvents(s, previousPlan, previousStatus, renewed, "period_ended", now)...)
}

// step memproses satu akhir periode. Mengembalikan true bila periode baru dimulai.
func (l *Lifecycle) step(ctx context.Context, s *entity.Subscription, now time.Time) (bool, error) {
	end := *s.CurrentPeriodEnd
	if s.Status == valueobject.StatusPastDue {
		if !now.Before(end.Add(l.deps.Rules.ReadOnly)) {
			s.Expire(end.Add(l.deps.Rules.ReadOnly))
		}
		return false, nil
	}
	if s.CancelAtPeriodEnd {
		s.EndAsCanceled(end)
		return false, nil
	}
	if s.IsTrialing() && !s.ConvertAfterTrial {
		p, err := l.deps.Plans.FindDefaultForShare(ctx, s.SolutionID)
		if err != nil {
			return false, err
		}
		if p == nil {
			s.Expire(end)
			return false, nil
		}
		c, _ := p.ActiveCycle("")
		s.Renew(termsOf(p, c))
		return true, nil
	}
	planID, cycleID := s.PlanID, s.CycleID
	switch {
	case s.PendingPlanID != nil:
		planID, cycleID = *s.PendingPlanID, *s.PendingCycleID
	case !s.AutoRenew && !s.IsTrialing():
		s.MarkPastDue()
		return false, nil
	}
	// Plan / siklus yang sudah nonaktif tetap dipakai: sudah menjadi hak subscription ini.
	p, err := l.deps.Plans.FindByIDForShare(ctx, planID)
	if err != nil {
		return false, err
	}
	c, _ := p.CycleByID(cycleID)
	s.Renew(termsOf(p, c))
	return true, nil
}

// refreshSnapshots menyalin ulang benefit plan dan seluruh add-on aktif.
func (l *Lifecycle) refreshSnapshots(ctx context.Context, s *entity.Subscription, now time.Time) error {
	rows, err := l.snapshots.ForPlan(ctx, s, now)
	if err != nil {
		return err
	}
	if err := l.deps.Snapshots.ReplacePlanSnapshots(ctx, s.ID, rows); err != nil {
		return err
	}
	addons, err := l.deps.SubscriptionAddons.ListActive(ctx, s.ID)
	if err != nil {
		return err
	}
	for _, a := range addons {
		rows, err := l.snapshots.ForAddon(ctx, a, now)
		if err != nil {
			return err
		}
		if err := l.deps.Snapshots.ReplaceAddonSnapshots(ctx, a.ID, rows); err != nil {
			return err
		}
	}
	return nil
}

// CompanyStatusChanged menyesuaikan semua subscription live company: suspended menjeda, active
// melanjutkan dengan akhir periode digeser, closed membatalkan. Panggil di transaksi perubahan status,
// setelah baris company dikunci.
func (l *Lifecycle) CompanyStatusChanged(ctx context.Context, companyID string, status orgvo.CompanyStatus, now time.Time) error {
	subs, err := l.deps.Subscriptions.ListLiveByCompanyForUpdate(ctx, companyID)
	if err != nil {
		return err
	}
	for _, s := range subs {
		previous := s.Status
		switch status {
		case orgvo.CompanyStatusSuspended:
			s.Pause(now)
		case orgvo.CompanyStatusClosed:
			if err := s.Cancel(now); err != nil {
				return err
			}
		default:
			s.Resume(now)
		}
		if err := l.deps.Subscriptions.Save(ctx, s); err != nil {
			return err
		}
		if err := l.deps.Outbox.Append(ctx, changeEvents(s, s.PlanID, previous, false, "company_status_changed", now)...); err != nil {
			return err
		}
	}
	return nil
}

// NotifyTimed menulis entitlement.changed untuk hak yang berubah hanya karena waktu: masa tenggang habis
// dan override berakhir. Akses sendiri dihitung saat dibaca, tidak menunggu proses ini.
func (l *Lifecycle) NotifyTimed(ctx context.Context, now time.Time) (int, error) {
	graceEnded, err := l.drain(ctx, func(ctx context.Context) (*port.OutboxEvent, error) {
		s, err := l.deps.Subscriptions.ClaimGraceEnded(ctx, now, l.deps.Rules.Grace)
		if err != nil || s == nil {
			return nil, err
		}
		ev := entitlementChanged(s, "grace_ended", now)
		return &ev, nil
	})
	if err != nil {
		return graceEnded, err
	}
	expired, err := l.drain(ctx, func(ctx context.Context) (*port.OutboxEvent, error) {
		o, err := l.deps.Overrides.ClaimExpired(ctx, now)
		if err != nil || o == nil {
			return nil, err
		}
		ev := port.OutboxEvent{
			EventType: event.TypeEntitlementChanged, CompanyID: &o.CompanyID, SolutionID: &o.SolutionID,
			Payload: event.EntitlementChangedPayload{CompanyID: o.CompanyID, SolutionID: o.SolutionID, Reason: "override_expired", OccurredAt: now.UTC()},
		}
		return &ev, nil
	})
	return graceEnded + expired, err
}

// drain menjalankan claim sampai habis, satu transaksi per event.
func (l *Lifecycle) drain(ctx context.Context, claim func(ctx context.Context) (*port.OutboxEvent, error)) (int, error) {
	for done := 0; ; done++ {
		var ev *port.OutboxEvent
		err := l.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
			var err error
			if ev, err = claim(ctx); err != nil || ev == nil {
				return err
			}
			return l.deps.Outbox.Append(ctx, *ev)
		})
		if err != nil || ev == nil {
			return done, err
		}
	}
}

// RemindTrials memberi tahu pemegang company.manage bahwa trial akan berakhir, sekali per batas hari per
// tanggal akhir. Batas yang terlewat (mis. trial 3 hari) tidak dikirim terpisah.
func (l *Lifecycle) RemindTrials(ctx context.Context, now time.Time) (int, error) {
	if !l.deps.Mail.Enabled() {
		return 0, nil
	}
	ids, err := l.deps.Subscriptions.ListTrialsEnding(ctx, now, now.Add(time.Duration(trialReminderDays[0])*day))
	if err != nil {
		return 0, err
	}
	sent := 0
	var errs []error
	for _, id := range ids {
		err := l.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
			s, err := l.deps.Subscriptions.FindByIDForUpdate(ctx, id)
			if err != nil {
				return err
			}
			n, err := l.remind(ctx, s, now)
			sent += n
			return err
		})
		errs = append(errs, err)
	}
	return sent, errors.Join(errs...)
}

func (l *Lifecycle) remind(ctx context.Context, s *entity.Subscription, now time.Time) (int, error) {
	if !s.IsTrialing() || s.PausedAt != nil || s.CancelAtPeriodEnd || !s.TrialEndsAt.After(now) {
		return 0, nil // berubah sejak daftar dibaca
	}
	left := s.TrialEndsAt.Sub(now)
	due := false
	for _, d := range trialReminderDays {
		if left > time.Duration(d)*day {
			break
		}
		marked, err := l.deps.Trials.MarkReminded(ctx, s.ID, *s.TrialEndsAt, d)
		if err != nil {
			return 0, err
		}
		due = due || marked
	}
	if !due {
		return 0, nil
	}
	consoleID, err := l.deps.Console.ConsoleSolutionID(ctx)
	if err != nil {
		return 0, err
	}
	grants, err := l.deps.Grants.PermissionGrants(ctx, s.CompanyID, consoleID, authzconstant.PermCompanyManage)
	if err != nil {
		return 0, err
	}
	sol, err := l.deps.Solutions.FindByID(ctx, s.SolutionID)
	if err != nil {
		return 0, err
	}
	sent := 0
	seen := map[string]bool{}
	for _, g := range grants {
		if seen[g.UserID] {
			continue
		}
		if ok, _ := authzservice.Evaluate([]authzentity.Grant{g.Grant}, authzconstant.PermCompanyManage, authzservice.CompanyScope(s.CompanyID)); !ok {
			continue
		}
		seen[g.UserID] = true
		u, err := l.deps.Users.FindByID(ctx, g.UserID)
		if err != nil {
			return sent, err
		}
		// Hanya ke alamat yang terbukti milik user.
		if u.EmailVerifiedAt == nil || u.Email.Value() == "" || !u.IsActive() {
			continue
		}
		if err := l.deps.Mail.Enqueue(ctx, port.MailJob{
			Kind: port.MailJobMessage, Locale: u.MailLocale(l.deps.Locale), Template: port.MailTemplateTrialEnding, To: u.Email.Value(), Name: u.Name,
			App: sol.Name, Days: int((left + day - 1) / day), Link: l.deps.ConsoleURL + "/",
		}, *s.TrialEndsAt); err != nil {
			return sent, err
		}
		sent++
	}
	return sent, nil
}

func termsOf(p *planentity.Plan, c planentity.Cycle) entity.PlanTerms {
	return entity.PlanTerms{
		PlanID: p.ID, SolutionID: p.SolutionID, CycleID: c.ID, CycleCode: c.Code, Months: c.Months, Price: c.Price, Currency: p.Currency,
	}
}

// changeEvents memilih event menurut apa yang berubah, beserta entitlement.changed.
func changeEvents(s *entity.Subscription, previousPlan string, previousStatus valueobject.SubscriptionStatus, renewed bool, reason string, now time.Time) []port.OutboxEvent {
	var out []port.OutboxEvent
	if s.PlanID != previousPlan {
		out = append(out, subscriptionEvent(event.TypeSubscriptionPlanChanged, s, previousPlan, ""))
	}
	if s.Status != previousStatus {
		out = append(out, subscriptionEvent(event.TypeSubscriptionStatusChanged, s, "", previousStatus.String()))
	}
	if len(out) == 0 {
		t := event.TypeSubscriptionUpdated
		if renewed {
			t = event.TypeSubscriptionRenewed
		}
		out = append(out, subscriptionEvent(t, s, "", ""))
	}
	return append(out, entitlementChanged(s, reason, now))
}
