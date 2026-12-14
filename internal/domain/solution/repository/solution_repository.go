package repository

import (
	"context"

	"platform-service/internal/domain/solution/entity"
	"platform-service/internal/domain/solution/valueobject"
)

type SolutionRepository interface {
	Save(ctx context.Context, s *entity.Solution) error
	FindByID(ctx context.Context, id string) (*entity.Solution, error)
	FindByCode(ctx context.Context, code string) (*entity.Solution, error)
	// FindByIDForUpdate mengunci baris solution sampai transaksi selesai
	// (panggil di dalam Transactor.WithTx), mis. untuk serialisasi catalog sync.
	FindByIDForUpdate(ctx context.Context, id string) (*entity.Solution, error)
	// SetAccessMode mengganti access_mode; Save tidak pernah mengubahnya.
	SetAccessMode(ctx context.Context, id string, mode valueobject.AccessMode) error
	// LockCatalog menyerialkan perubahan katalog (plan, add-on, benefit) satu solution tanpa menghalangi
	// penyimpanan subscription yang merujuk solution ini.
	LockCatalog(ctx context.Context, id string) error
	// ShareCatalog menahan katalog solution (permission, plan, add-on, benefit) tetap selama transaksi
	// tanpa saling menghalangi pembaca lain yang juga menahan (impor bersamaan).
	ShareCatalog(ctx context.Context, id string) error
	// ListLaunchable — solution active yang punya launch_url (launcher / menu apps), urut nama.
	ListLaunchable(ctx context.Context) ([]*entity.Solution, error)
	// ListActive — semua solution active (sumber allowlist origin CORS).
	ListActive(ctx context.Context) ([]*entity.Solution, error)
}
