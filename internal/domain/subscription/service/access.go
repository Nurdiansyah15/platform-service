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
}

// AccessRules — batas waktu langganan past_due, dihitung sejak akhir periode.
type AccessRules struct {
	// Grace — akses tetap penuh. ReadOnly — setelah Grace, akses baca saja sampai batas ini.
	Grace, ReadOnly time.Duration
}

// Evaluate menghitung akses dari langganan, status company, dan waktu, sehingga tidak bergantung pada
// proses latar yang mengubah status. s nil = tidak berlangganan.
//   - tidak berlangganan, canceled, expired, atau company closed → none
//   - trialing / active → full
//   - past_due → full sampai Grace, read_only sampai ReadOnly, lalu none
//   - company suspended → paling tinggi read_only
func (r AccessRules) Evaluate(s *entity.Subscription, company orgvo.CompanyStatus, now time.Time) Access {
	if s == nil || !s.Status.IsLive() || company == orgvo.CompanyStatusClosed {
		return Access{Mode: AccessNone}
	}
	suspended := company != orgvo.CompanyStatusActive

	if s.Status != valueobject.StatusPastDue {
		if suspended {
			return Access{Mode: AccessReadOnly}
		}
		return Access{Mode: AccessFull}
	}
	if s.CurrentPeriodEnd == nil {
		return Access{Mode: AccessReadOnly}
	}
	graceEnds, readOnlyEnds := s.CurrentPeriodEnd.Add(r.Grace).UTC(), s.CurrentPeriodEnd.Add(r.ReadOnly).UTC()
	switch {
	case now.Before(graceEnds) && !suspended:
		return Access{Mode: AccessFull, NextChangeAt: &graceEnds}
	case now.Before(readOnlyEnds):
		return Access{Mode: AccessReadOnly, NextChangeAt: &readOnlyEnds}
	default:
		return Access{Mode: AccessNone}
	}
}
