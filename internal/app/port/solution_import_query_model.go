package port

import (
	"context"

	"platform-service/internal/app/dto"
)

type ImportListReadQuery struct {
	SolutionID string
	Status     *string
	CompanyID  *string
	dto.PaginationParams
}

type ImportRefListReadQuery struct {
	ImportID   string
	EntityType *string
	dto.PaginationParams
}

// ImportQueryReadModel — riwayat impor solution dan pemetaan ref per impor.
type ImportQueryReadModel interface {
	List(ctx context.Context, q ImportListReadQuery) ([]dto.ImportListItem, dto.Meta, error)
	ListRefs(ctx context.Context, q ImportRefListReadQuery) ([]dto.ImportRefItem, dto.Meta, error)
}
