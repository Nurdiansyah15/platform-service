package service

import (
	"time"

	orgvo "platform-service/internal/domain/organization/valueobject"
	"platform-service/internal/domain/subscription/entity"
	"platform-service/internal/domain/subscription/valueobject"
)

// AccessMode — tingkat akses company ke satu solution menurut langganannya.
type AccessMode string

const (
	AccessFull     AccessMode = "full"
	AccessReadOnly AccessMode = "read_only"
	AccessNone     AccessMode = "none"
)

// Access adalah hasil evaluasi. NextChangeAt = saat tingkat akses berikutnya mulai berlaku bila tidak
// ada perubahan lain (nil = tidak ada yang dijadwalkan waktu).
type Access struct {
	Mode         AccessMode
	NextChangeAt *time.Time
	// GraceEndsAt — akhir masa tenggang (past_due dan kontrak bertanggal).
	GraceEndsAt *time.Time
}

// AccessRules — batas waktu langganan past_due, dihitung sejak akhir periode.
type AccessRules struct {
	// Grace — akses tetap penuh. ReadOnly — setelah Grace, akses baca saja sampai batas ini.
	Grace, ReadOnly time.Duration
}

// Evaluate menghitung akses dari langganan, status company, dan waktu, sehingga tidak bergantung pada
// proses latar yang mengubah status. s nil = tidak berlangganan.
//   - tidak berlangganan, canceled, expired, atau company closed → none
//   - lewat periode dengan pembatalan terjadwal → none
//   - trialing lewat tanpa pilihan plan → read_only sampai worker memindahkannya ke plan default
//   - past_due, atau active tanpa auto_renew (dan tanpa plan terjadwal) lewat periode → full sampai Grace, read_only sampai
//     ReadOnly, lalu none
//   - selain itu → full
//   - company suspended → paling tinggi read_only, dan periode tidak berjalan
func (r AccessRules) Evaluate(s *entity.Subscription, company orgvo.CompanyStatus, now time.Time) Access {
	if s == nil || !s.Status.IsLive() || company == orgvo.CompanyStatusClosed {
		return Access{Mode: AccessNone}
	}
	if s.PausedAt != nil && now.After(*s.PausedAt) {
		now = *s.PausedAt
	}
	a := r.evaluate(s, now)
	if company != orgvo.CompanyStatusActive {
		if a.Mode == AccessFull {
			a.Mode = AccessReadOnly
		}
		a.NextChangeAt = nil
	}
	return a
}

func (r AccessRules) evaluate(s *entity.Subscription, now time.Time) Access {
	if s.CurrentPeriodEnd == nil {
		if s.Status == valueobject.StatusPastDue {
			return Access{Mode: AccessReadOnly}
		}
		return Access{Mode: AccessFull}
	}
	end := s.CurrentPeriodEnd.UTC()
	ended := !now.Before(end)
	switch {
	case s.Status == valueobject.StatusPastDue, s.Status == valueobject.StatusActive && !s.AutoRenew && !s.CancelAtPeriodEnd && s.PendingPlanID == nil:
		graceEnds, readOnlyEnds := end.Add(r.Grace), end.Add(r.ReadOnly)
		switch {
		case now.Before(graceEnds):
			return Access{Mode: AccessFull, NextChangeAt: &graceEnds, GraceEndsAt: &graceEnds}
		case now.Before(readOnlyEnds):
			return Access{Mode: AccessReadOnly, NextChangeAt: &readOnlyEnds, GraceEndsAt: &graceEnds}
		default:
			return Access{Mode: AccessNone}
		}
	case s.CancelAtPeriodEnd:
		if ended {
			return Access{Mode: AccessNone}
		}
		return Access{Mode: AccessFull, NextChangeAt: &end}
	case s.IsTrialing() && !s.ConvertAfterTrial:
		if ended {
			return Access{Mode: AccessReadOnly}
		}
		return Access{Mode: AccessFull, NextChangeAt: &end}
	default:
		return Access{Mode: AccessFull}
	}
}
