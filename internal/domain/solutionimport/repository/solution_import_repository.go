package repository

import (
	"context"
	"time"

	"platform-service/internal/domain/solutionimport/entity"
)

type ImportRepository interface {
	// Lock mengambil kunci transaksi (advisory) untuk kunci impor (solution, instance, company_ref).
	// Menunggu impor lain yang memegangnya; lewat batas tunggu → CodeImportInProgress. Di luar
	// transaksi → CodeImportRequiresTx. Kunci lepas saat transaksi selesai.
	Lock(ctx context.Context, solutionID, sourceInstance, companyRef string) error
	// FindLiveByKey — impor applied / completed untuk kunci impor; tidak ada → CodeImportNotFound.
	FindLiveByKey(ctx context.Context, solutionID, sourceInstance, companyRef string) (*entity.Import, error)
	// FindByID — impor milik solution; tidak ada atau milik solution lain → CodeImportNotFound.
	FindByID(ctx context.Context, solutionID, id string) (*entity.Import, error)
	// FindByIDForUpdate — sama dengan FindByID, mengunci baris (complete, revert).
	FindByIDForUpdate(ctx context.Context, solutionID, id string) (*entity.Import, error)
	// Save menyisipkan impor baru. Impor live lain untuk kunci sumber atau company yang sama →
	// CodeImportCompanyTaken.
	Save(ctx context.Context, i *entity.Import) error
	// Update menyimpan status, run terakhir, dan waktu.
	Update(ctx context.Context, i *entity.Import) error
	// AppendRun mencatat run; nomor run diisi berurutan per impor.
	AppendRun(ctx context.Context, run *entity.Run) error
	// LastRun — run terakhir; belum ada → CodeImportNotFound.
	LastRun(ctx context.Context, importID string) (*entity.Run, error)
	// HasForeignEvents — ada event company sejak waktu itu yang tidak ditulis impor ini (payload tanpa
	// import_id yang sama): company sudah diubah di luar impor (penghalang revert).
	HasForeignEvents(ctx context.Context, companyID, importID string, since time.Time) (bool, error)
}

type ExternalRefRepository interface {
	// FindMany — pemetaan untuk ref yang diminta (dipanggil di bawah Lock); ref tanpa pemetaan tidak
	// ada di hasil.
	FindMany(ctx context.Context, solutionID, sourceInstance string, t entity.EntityType, refs []string) (map[string]*entity.ExternalRef, error)
	// FindByImport — semua pemetaan yang dibuat / diperbarui impor (refs, revert).
	FindByImport(ctx context.Context, importID string) ([]*entity.ExternalRef, error)
	// Upsert menyimpan pemetaan (insert atau perbarui platform_id tetap, hash, import). Entitas
	// platform yang sudah dipetakan ke ref lain → CodeImportRefConflict.
	Upsert(ctx context.Context, refs []*entity.ExternalRef) error
	// Delete melepas pemetaan satu jenis untuk ref tertentu (mis. penugasan yang dicabut).
	Delete(ctx context.Context, solutionID, sourceInstance string, t entity.EntityType, refs []string) error
	// DeleteByImport melepas seluruh pemetaan impor.
	DeleteByImport(ctx context.Context, importID string) error
	// ReleaseByImport melepas pemetaan impor yang di-revert kecuali user origin created: akun yang
	// dinonaktifkan revert dipakai kembali oleh impor berikutnya dengan kunci sumber yang sama.
	ReleaseByImport(ctx context.Context, importID string) error
}
