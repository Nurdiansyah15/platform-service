package service_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	orgvo "platform-service/internal/domain/organization/valueobject"
	"platform-service/internal/domain/subscription/entity"
	"platform-service/internal/domain/subscription/service"
	"platform-service/internal/domain/subscription/valueobject"
)

func TestAccessRules_Evaluate(t *testing.T) {
	const day = 24 * time.Hour
	rules := service.AccessRules{Grace: 7 * day, ReadOnly: 30 * day}
	end := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	grace, readOnly := end.Add(7*day), end.Add(30*day)
	far := end.Add(1000 * day)
	active, suspended, closed := orgvo.CompanyStatusActive, orgvo.CompanyStatusSuspended, orgvo.CompanyStatusClosed
	const ns = time.Nanosecond

	for _, tc := range []struct {
		name    string
		status  valueobject.SubscriptionStatus
		company orgvo.CompanyStatus
		now     time.Time
		want    service.AccessMode
		next    *time.Time
	}{
		{"tidak berlangganan", "", active, end, service.AccessNone, nil},
		{"canceled", valueobject.StatusCanceled, active, end.Add(-day), service.AccessNone, nil},
		{"expired", valueobject.StatusExpired, active, end.Add(-day), service.AccessNone, nil},
		{"active", valueobject.StatusActive, active, end.Add(-day), service.AccessFull, nil},
		{"active lewat periode: menunggu perpanjangan", valueobject.StatusActive, active, far, service.AccessFull, nil},
		{"trialing", valueobject.StatusTrialing, active, end.Add(-day), service.AccessFull, &end},
		{"past_due sebelum akhir periode", valueobject.StatusPastDue, active, end.Add(-day), service.AccessFull, &grace},
		{"past_due tepat sebelum tenggang habis", valueobject.StatusPastDue, active, grace.Add(-ns), service.AccessFull, &grace},
		{"past_due tepat saat tenggang habis", valueobject.StatusPastDue, active, grace, service.AccessReadOnly, &readOnly},
		{"past_due tepat sebelum baca saja habis", valueobject.StatusPastDue, active, readOnly.Add(-ns), service.AccessReadOnly, &readOnly},
		{"past_due tepat saat baca saja habis", valueobject.StatusPastDue, active, readOnly, service.AccessNone, nil},
		{"suspended + active", valueobject.StatusActive, suspended, end, service.AccessReadOnly, nil},
		{"suspended + trialing", valueobject.StatusTrialing, suspended, end, service.AccessReadOnly, nil},
		{"suspended + past_due dalam tenggang", valueobject.StatusPastDue, suspended, end, service.AccessReadOnly, nil},
		{"suspended + past_due habis", valueobject.StatusPastDue, suspended, readOnly, service.AccessNone, nil},
		{"closed + active", valueobject.StatusActive, closed, end, service.AccessNone, nil},
		{"closed + past_due", valueobject.StatusPastDue, closed, end, service.AccessNone, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var s *entity.Subscription
			if tc.status != "" {
				s = &entity.Subscription{Status: tc.status, AutoRenew: true, CurrentPeriodEnd: &end}
			}
			got := rules.Evaluate(s, tc.company, tc.now)
			assert.Equal(t, tc.want, got.Mode)
			assert.Equal(t, tc.next, got.NextChangeAt)
		})
	}

	got := rules.Evaluate(&entity.Subscription{Status: valueobject.StatusPastDue}, active, end)
	assert.Equal(t, service.Access{Mode: service.AccessReadOnly}, got, "past_due tanpa akhir periode")
}

func TestAccessRules_Schedule(t *testing.T) {
	const day = 24 * time.Hour
	rules := service.AccessRules{Grace: 7 * day, ReadOnly: 30 * day}
	end := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	grace, readOnly := end.Add(7*day), end.Add(30*day)
	pending := "plan"
	const ns = time.Nanosecond
	for _, tc := range []struct {
		name string
		edit func(s *entity.Subscription)
		comp orgvo.CompanyStatus
		now  time.Time
		want service.AccessMode
		next *time.Time
	}{
		{"batal terjadwal, sebelum akhir", func(s *entity.Subscription) { s.CancelAtPeriodEnd = true }, orgvo.CompanyStatusActive, end.Add(-ns), service.AccessFull, &end},
		{"batal terjadwal, tepat di akhir", func(s *entity.Subscription) { s.CancelAtPeriodEnd = true }, orgvo.CompanyStatusActive, end, service.AccessNone, nil},
		{"batal terjadwal menang atas kontrak", func(s *entity.Subscription) { s.CancelAtPeriodEnd, s.AutoRenew = true, false }, orgvo.CompanyStatusActive, end, service.AccessNone, nil},
		{"trial, sebelum akhir", func(s *entity.Subscription) { s.Status = valueobject.StatusTrialing }, orgvo.CompanyStatusActive, end.Add(-ns), service.AccessFull, &end},
		{"trial habis, worker belum jalan", func(s *entity.Subscription) { s.Status = valueobject.StatusTrialing }, orgvo.CompanyStatusActive, end, service.AccessReadOnly, nil},
		{"trial habis, plan sudah dipilih", func(s *entity.Subscription) { s.Status, s.ConvertAfterTrial = valueobject.StatusTrialing, true }, orgvo.CompanyStatusActive, end, service.AccessFull, nil},
		{"trial dibatalkan", func(s *entity.Subscription) {
			s.Status, s.CancelAtPeriodEnd, s.ConvertAfterTrial = valueobject.StatusTrialing, true, true
		}, orgvo.CompanyStatusActive, end, service.AccessNone, nil},
		{"kontrak, sebelum akhir", func(s *entity.Subscription) { s.AutoRenew = false }, orgvo.CompanyStatusActive, end.Add(-ns), service.AccessFull, &grace},
		{"kontrak lewat, dalam tenggang", func(s *entity.Subscription) { s.AutoRenew = false }, orgvo.CompanyStatusActive, grace.Add(-ns), service.AccessFull, &grace},
		{"kontrak lewat, baca saja", func(s *entity.Subscription) { s.AutoRenew = false }, orgvo.CompanyStatusActive, grace, service.AccessReadOnly, &readOnly},
		{"kontrak lewat, habis", func(s *entity.Subscription) { s.AutoRenew = false }, orgvo.CompanyStatusActive, readOnly, service.AccessNone, nil},
		{"kontrak dengan plan terjadwal", func(s *entity.Subscription) { s.AutoRenew, s.PendingPlanID = false, &pending }, orgvo.CompanyStatusActive, readOnly, service.AccessFull, nil},
		{"trial tanpa auto_renew tetap trial", func(s *entity.Subscription) { s.Status, s.AutoRenew = valueobject.StatusTrialing, false }, orgvo.CompanyStatusActive, end, service.AccessReadOnly, nil},
		{"dijeda sebelum trial habis", func(s *entity.Subscription) {
			at := end.Add(-day)
			s.Status, s.CancelAtPeriodEnd, s.PausedAt = valueobject.StatusTrialing, true, &at
		}, orgvo.CompanyStatusSuspended, end.Add(100 * day), service.AccessReadOnly, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &entity.Subscription{Status: valueobject.StatusActive, AutoRenew: true, CurrentPeriodEnd: &end}
			tc.edit(s)
			got := rules.Evaluate(s, tc.comp, tc.now)
			assert.Equal(t, tc.want, got.Mode)
			assert.Equal(t, tc.next, got.NextChangeAt)
		})
	}
}
