package user

import (
	"context"

	"platform-service/internal/domain/user/event"
	"platform-service/internal/domain/user/valueobject"
)

// DeactivateForImport menonaktifkan akun hasil impor yang dibatalkan (revert) seperti ChangeStatus:
// baris user dikunci, event user.status_changed. Dipanggil di dalam transaksi revert; pemanggil yang
// memastikan akun dibuat impor dan tidak punya keanggotaan lain. Sudah inactive = false.
func (uc *UserUseCase) DeactivateForImport(ctx context.Context, userID string) (bool, error) {
	u, err := uc.deps.Repo.FindByIDForUpdate(ctx, userID)
	if err != nil {
		return false, err
	}
	changed, err := u.ChangeStatus(valueobject.UserStatusInactive.String(), uc.now())
	if err != nil || !changed {
		return false, err
	}
	if err := uc.deps.Repo.Save(ctx, u); err != nil {
		return false, err
	}
	return true, uc.deps.Outbox.Append(ctx, Event(event.TypeUserStatusChanged, u))
}

// ReactivateForImport mengaktifkan kembali akun yang dinonaktifkan revert impor, saat impor berikutnya
// dengan kunci sumber yang sama memakainya kembali. Hanya inactive → active; status lain = false.
func (uc *UserUseCase) ReactivateForImport(ctx context.Context, userID string) (bool, error) {
	u, err := uc.deps.Repo.FindByIDForUpdate(ctx, userID)
	if err != nil {
		return false, err
	}
	if u.Status != valueobject.UserStatusInactive {
		return false, nil
	}
	if _, err := u.ChangeStatus(valueobject.UserStatusActive.String(), uc.now()); err != nil {
		return false, err
	}
	if err := uc.deps.Repo.Save(ctx, u); err != nil {
		return false, err
	}
	return true, uc.deps.Outbox.Append(ctx, Event(event.TypeUserStatusChanged, u))
}
