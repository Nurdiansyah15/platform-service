package entity

import (
	"slices"
	"time"

	"platform-service/internal/domain/webhook/valueobject"
)

// Update mengubah endpoint; nil = tidak diubah. Jenis event yang baru dipilih, dan semua jenis saat
// endpoint diaktifkan kembali, hanya menerima event yang terjadi sejak sekarang: event lama tidak
// membanjiri penerima (tersedia lewat GET /events). Mengembalikan apakah ada perubahan.
func (e *Endpoint) Update(url *string, eventTypes []string, status *valueobject.EndpointStatus, now time.Time) bool {
	now = now.UTC()
	changed := false
	if url != nil && *url != e.URL {
		e.URL, changed = *url, true
	}
	reactivated := status != nil && *status == valueobject.EndpointActive && e.Status != valueobject.EndpointActive
	if status != nil && *status != e.Status {
		e.Status, changed = *status, true
	}
	if eventTypes == nil {
		eventTypes = e.EventTypes
	}
	if !slices.Equal(eventTypes, e.EventTypes) || reactivated {
		since := make(map[string]time.Time, len(eventTypes))
		for _, t := range eventTypes {
			if prev, ok := e.EventTypeSince[t]; ok {
				since[t] = prev
			}
			if reactivated || !slices.Contains(e.EventTypes, t) {
				since[t] = now
			}
		}
		e.EventTypes, e.EventTypeSince, changed = eventTypes, since, true
	}
	if changed {
		e.UpdatedAt = now
	}
	return changed
}

// RotateSecret mengganti secret; pengiriman berikutnya langsung memakai yang baru.
func (e *Endpoint) RotateSecret(encrypted string, now time.Time) {
	e.SecretEncrypted = encrypted
	e.UpdatedAt = now.UTC()
}

// Delete menghentikan endpoint secara permanen (riwayat pengiriman tetap disimpan) dan membuang secret-nya.
func (e *Endpoint) Delete(now time.Time) {
	t := now.UTC()
	e.Status, e.SecretEncrypted, e.DeletedAt, e.UpdatedAt = valueobject.EndpointDisabled, "", &t, t
}
