package port

import (
	"context"
	"time"

	"platform-service/internal/app/dto"
)

type OrgUnitListReadQuery struct {
	// ParentID = company_id pemilik branch.
	ParentID string
	Status   *string
	Search   *string // code / name
	dto.PaginationParams
}

type OrgUnitReadItem struct {
	ID        string
	ParentID  string
	Name      string
	Code      string
	Status    string
	CreatedAt time.Time
	UpdatedAt time.Time
	Timezone  *string
}

// SolutionBranchListReadQuery — cabang company beserta keadaannya di solution. Limited = false: semua
// cabang dianggap aktif.
type SolutionBranchListReadQuery struct {
	CompanyID  string
	SolutionID string
	Limited    bool
	Active     *bool
	Status     *string
	Search     *string // code / name
	dto.PaginationParams
}

type OrganizationQueryReadModel interface {
	ListBranches(ctx context.Context, q OrgUnitListReadQuery) ([]OrgUnitReadItem, dto.Meta, error)
	ListSolutionBranches(ctx context.Context, q SolutionBranchListReadQuery) ([]dto.SolutionBranchResponse, dto.Meta, error)
}
