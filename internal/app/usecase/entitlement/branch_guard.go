package entitlement

import (
	"context"
	"math/big"
	"time"

	"platform-service/internal/app/port"
	benefitentity "platform-service/internal/domain/benefit/entity"
	benefitrepo "platform-service/internal/domain/benefit/repository"
	benefitvo "platform-service/internal/domain/benefit/valueobject"
	"platform-service/internal/domain/entitlement/constant"
	entservice "platform-service/internal/domain/entitlement/service"
	domainerr "platform-service/internal/domain/errors"
	orgconstant "platform-service/internal/domain/organization/constant"
	orgentity "platform-service/internal/domain/organization/entity"
	orgevent "platform-service/internal/domain/organization/event"
	orgrepo "platform-service/internal/domain/organization/repository"
	subservice "platform-service/internal/domain/subscription/service"
	usagerepo "platform-service/internal/domain/usage/repository"
)

// unlimitedRoom — tidak ada batas jumlah cabang aktif.
const unlimitedRoom = -1

// BranchGuard mengelola cabang aktif solution ber-batas cabang: solution yang menegakkan batas langganan
// (access_mode subscription) dan punya benefit platform.branches ber-enforcement hard. Solution lain memakai
// seluruh cabang company. Semua method dipanggil di dalam transaksi; event solution_branch.* ditulis ke
// outbox di transaksi yang sama. Batas yang turun tidak menonaktifkan cabang (cabang lebih tetap jalan):
// aktivasi baru ditolak sampai jumlahnya kembali di bawah batas.
type BranchGuard struct {
	benefits benefitrepo.BenefitRepository
	resolver *entservice.Resolver
	usage    usagerepo.PlatformUsageRepository
	branches orgrepo.SolutionBranchRepository
	outbox   port.EventOutbox
	now      func() time.Time
}

func NewBranchGuard(benefits benefitrepo.BenefitRepository, resolver *entservice.Resolver, usage usagerepo.PlatformUsageRepository,
	branches orgrepo.SolutionBranchRepository, outbox port.EventOutbox) *BranchGuard {
	return &BranchGuard{benefits: benefits, resolver: resolver, usage: usage, branches: branches, outbox: outbox, now: time.Now}
}

// Limited — solution membatasi cabang aktif.
func (g *BranchGuard) Limited(ctx context.Context, solutionID string) (bool, error) {
	return g.usage.BranchesLimited(ctx, solutionID)
}

// Usable — cabang boleh dipakai di solution: solution tidak membatasi cabang, atau cabang aktif di sana.
func (g *BranchGuard) Usable(ctx context.Context, solutionID, branchID string) (bool, error) {
	limited, err := g.Limited(ctx, solutionID)
	if err != nil || !limited {
		return !limited, err
	}
	return g.branches.IsActive(ctx, solutionID, branchID)
}

// Activate mengaktifkan cabang di solution. Cabang (milik company, belum dihapus, status active) diperiksa
// pemanggil. Sudah aktif → tanpa perubahan. by kosong = sistem.
func (g *BranchGuard) Activate(ctx context.Context, companyID, solutionID, branchID string, by *string) error {
	limits, err := g.limits(ctx, solutionID)
	if err != nil {
		return err
	}
	if len(limits) == 0 {
		return domainerr.New(orgconstant.CodeSolutionBranchesNotLimited)
	}
	if err := g.usage.LockBranches(ctx, companyID, solutionID); err != nil {
		return err
	}
	active, err := g.branches.IsActive(ctx, solutionID, branchID)
	if err != nil || active {
		return err
	}
	room, err := g.room(ctx, companyID, solutionID, limits)
	if err != nil {
		return err
	}
	if room == 0 {
		return domainerr.New(constant.CodeBranchLimitReached)
	}
	return g.activate(ctx, companyID, solutionID, branchID, by)
}

// Deactivate menonaktifkan cabang di solution. Belum aktif → tanpa perubahan.
func (g *BranchGuard) Deactivate(ctx context.Context, companyID, solutionID, branchID string) error {
	limited, err := g.Limited(ctx, solutionID)
	if err != nil {
		return err
	}
	if !limited {
		return domainerr.New(orgconstant.CodeSolutionBranchesNotLimited)
	}
	if err := g.usage.LockBranches(ctx, companyID, solutionID); err != nil {
		return err
	}
	removed, err := g.branches.Deactivate(ctx, solutionID, branchID)
	if err != nil || !removed {
		return err
	}
	return g.outbox.Append(ctx, port.OutboxEvent{
		EventType: orgevent.TypeSolutionBranchDeactivated, CompanyID: &companyID, SolutionID: &solutionID, OccurredAt: g.now().UTC(),
		Payload: orgevent.SolutionBranchPayload{CompanyID: companyID, SolutionID: solutionID, BranchID: branchID},
	})
}

// Fill mengaktifkan cabang tertua yang belum aktif sampai batas (langganan baru). Solution yang tidak
// membatasi cabang dilewati.
func (g *BranchGuard) Fill(ctx context.Context, companyID, solutionID string) error {
	limits, err := g.limits(ctx, solutionID)
	if err != nil || len(limits) == 0 {
		return err
	}
	return g.fill(ctx, companyID, solutionID, limits)
}

// FillSolution menjalankan Fill untuk setiap company yang berlangganan live (solution baru mulai membatasi
// cabang: benefit hard baru, atau access_mode menjadi subscription).
func (g *BranchGuard) FillSolution(ctx context.Context, solutionID string) error {
	limits, err := g.limits(ctx, solutionID)
	if err != nil || len(limits) == 0 {
		return err
	}
	companies, err := g.branches.LiveCompanies(ctx, solutionID)
	if err != nil {
		return err
	}
	for _, companyID := range companies {
		if err := g.fill(ctx, companyID, solutionID, limits); err != nil {
			return err
		}
	}
	return nil
}

// BranchCreated mengaktifkan cabang baru di setiap solution ber-batas cabang yang dilanggan company,
// selama masih ada ruang. Penuh → cabang dibiarkan tidak aktif.
func (g *BranchGuard) BranchCreated(ctx context.Context, companyID, branchID string) error {
	solutions, err := g.branches.LimitedSolutions(ctx, companyID)
	if err != nil {
		return err
	}
	for _, solutionID := range solutions {
		limits, err := g.limits(ctx, solutionID)
		if err != nil {
			return err
		}
		if len(limits) == 0 {
			continue
		}
		if err := g.usage.LockBranches(ctx, companyID, solutionID); err != nil {
			return err
		}
		room, err := g.room(ctx, companyID, solutionID, limits)
		if err != nil {
			return err
		}
		if room == 0 {
			continue
		}
		if err := g.activate(ctx, companyID, solutionID, branchID, nil); err != nil {
			return err
		}
	}
	return nil
}

// BranchDeleted melepas cabang yang dihapus dari semua solution (tanpa event: branch.deleted sudah cukup).
func (g *BranchGuard) BranchDeleted(ctx context.Context, branchID string) error {
	return g.branches.RemoveBranch(ctx, branchID)
}

func (g *BranchGuard) fill(ctx context.Context, companyID, solutionID string, limits []*benefitentity.Benefit) error {
	if err := g.usage.LockBranches(ctx, companyID, solutionID); err != nil {
		return err
	}
	room, err := g.room(ctx, companyID, solutionID, limits)
	if err != nil || room == 0 {
		return err
	}
	ids, err := g.branches.Inactive(ctx, companyID, solutionID, int(room))
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := g.activate(ctx, companyID, solutionID, id, nil); err != nil {
			return err
		}
	}
	return nil
}

func (g *BranchGuard) activate(ctx context.Context, companyID, solutionID, branchID string, by *string) error {
	sb := orgentity.NewSolutionBranch(companyID, solutionID, branchID, by, g.now())
	added, err := g.branches.Activate(ctx, sb)
	if err != nil || !added {
		return err
	}
	return g.outbox.Append(ctx, port.OutboxEvent{
		EventType: orgevent.TypeSolutionBranchActivated, CompanyID: &companyID, SolutionID: &solutionID, OccurredAt: sb.ActivatedAt,
		Payload: orgevent.SolutionBranchPayload{CompanyID: companyID, SolutionID: solutionID, BranchID: branchID,
			ActivatedAt: &sb.ActivatedAt, ActivatedBy: by},
	})
}

// limits — benefit yang membatasi cabang aktif solution; kosong = solution tidak membatasi cabang.
func (g *BranchGuard) limits(ctx context.Context, solutionID string) ([]*benefitentity.Benefit, error) {
	limited, err := g.Limited(ctx, solutionID)
	if err != nil || !limited {
		return nil, err
	}
	all, err := g.benefits.ListByUsageSource(ctx, solutionID, string(benefitvo.UsageSourceBranches))
	if err != nil {
		return nil, err
	}
	out := make([]*benefitentity.Benefit, 0, len(all))
	for _, b := range all {
		if b.LimitsBranches() {
			out = append(out, b)
		}
	}
	return out, nil
}

// room — sisa cabang yang boleh diaktifkan (unlimitedRoom = tanpa batas, 0 = penuh). Panggil setelah
// LockBranches. Akses none = tanpa ruang; benefit yang tidak diberikan plan = batas nol.
func (g *BranchGuard) room(ctx context.Context, companyID, solutionID string, limits []*benefitentity.Benefit) (int64, error) {
	src, err := g.resolver.Resolve(ctx, companyID, solutionID, g.now())
	if err != nil {
		return 0, err
	}
	if src.Access.Mode == subservice.AccessNone {
		return 0, nil
	}
	used, err := g.usage.SolutionBranches(ctx, companyID, solutionID)
	if err != nil {
		return 0, err
	}
	room := int64(unlimitedRoom)
	for _, b := range limits {
		ent := src.Entitlement(b)
		if ent.Unlimited {
			continue
		}
		limit := int64(0)
		if ent.Limit != nil {
			limit = new(big.Int).Quo(ent.Limit.Num(), ent.Limit.Denom()).Int64()
		}
		free := max(limit-used, 0)
		if room == unlimitedRoom || free < room {
			room = free
		}
	}
	return room, nil
}
