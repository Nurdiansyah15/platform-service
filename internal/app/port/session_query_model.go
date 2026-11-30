package port

import (
	"context"

	"platform-service/internal/app/dto"
)

type SessionListReadQuery struct {
	UserID string
	dto.PaginationParams
}

type SessionQueryReadModel interface {
	// ListActive — sesi user yang belum dicabut & belum kedaluwarsa, terbaru lebih dulu.
	// IsCurrent belum diisi.
	ListActive(ctx context.Context, q SessionListReadQuery) ([]dto.ActiveSessionResponse, dto.Meta, error)
}
