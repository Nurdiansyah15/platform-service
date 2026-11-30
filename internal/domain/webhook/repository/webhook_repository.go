package repository

import (
	"context"
	"time"

	"platform-service/internal/domain/webhook/entity"
)

type EndpointRepository interface {
	Save(ctx context.Context, e *entity.Endpoint) error
	// FindByID mengabaikan endpoint terhapus. Tidak ada → CodeWebhookNotFound.
	FindByID(ctx context.Context, id string) (*entity.Endpoint, error)
	// FindByIDForUpdate seperti FindByID dengan kunci baris sampai transaksi selesai.
	FindByIDForUpdate(ctx context.Context, id string) (*entity.Endpoint, error)
}

type DeliveryRepository interface {
	// FanOut membuat delivery pending untuk event yang relevan bagi endpoint active
	// (aturan routing spec §2.9). Idempotent. Mengembalikan jumlah delivery baru.
	FanOut(ctx context.Context, now time.Time, limit int) (int, error)
	// ClaimDue mengunci delivery yang jatuh tempo dengan lease (aman multi-worker).
	ClaimDue(ctx context.Context, now time.Time, lease time.Duration, limit int) ([]*entity.Delivery, error)
	// FindForUpdate memuat & mengunci delivery. Tidak ada → CodeDeliveryNotFound.
	FindForUpdate(ctx context.Context, id string) (*entity.DeliveryState, error)
	// Requeue menjadwalkan ulang delivery sekarang dengan jatah percobaan baru.
	Requeue(ctx context.Context, id string, now time.Time) error
	SaveOutcome(ctx context.Context, deliveryID string, o entity.Outcome) error
}
