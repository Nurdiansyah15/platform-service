// Package password berisi aturan password baru yang dipakai bersama usecase user, organization,
// dan recovery.
package password

import (
	"context"
	"time"

	"platform-service/internal/app/port"
	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/user/constant"
	"platform-service/internal/domain/user/entity"
	userrepo "platform-service/internal/domain/user/repository"
	"platform-service/internal/domain/user/service"
)

type Manager struct {
	policy  service.PasswordPolicy
	hasher  port.PasswordHasher
	history userrepo.PasswordHistoryRepository
}

func NewManager(policy service.PasswordPolicy, hasher port.PasswordHasher, history userrepo.PasswordHistoryRepository) *Manager {
	return &Manager{policy: policy, hasher: hasher, history: history}
}

func (m *Manager) Policy() service.PasswordPolicy { return m.policy }

// Prepare memvalidasi password baru dan mengembalikan hash-nya. u nil = user baru. Panggil di
// luar transaksi: bcrypt lambat.
func (m *Manager) Prepare(ctx context.Context, u *entity.User, raw string) (string, error) {
	if err := m.policy.Validate(raw); err != nil {
		return "", err
	}
	if u != nil {
		used := []string{}
		if u.HasPassword() {
			used = append(used, *u.PasswordHash)
		}
		if m.policy.History > 0 {
			recent, err := m.history.ListRecent(ctx, u.ID, m.policy.History)
			if err != nil {
				return "", err
			}
			used = append(used, recent...)
		}
		for i, h := range used {
			// Hash yang sedang dipakai biasanya juga ada di riwayat; cukup diperiksa sekali.
			if (i == 0 || h != used[0]) && m.hasher.Verify(h, raw) {
				return "", domainerr.New(constant.CodeUserPasswordReused)
			}
		}
	}
	return m.hasher.Hash(raw)
}

// Record mencatat hash baru ke riwayat (panggil di dalam transaksi penyimpanan password).
func (m *Manager) Record(ctx context.Context, userID, hash string, now time.Time) error {
	if m.policy.History <= 0 {
		return nil
	}
	return m.history.Add(ctx, userID, hash, m.policy.History, now)
}
