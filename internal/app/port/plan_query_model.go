package port

import (
	"context"
	"encoding/json"

	"platform-service/internal/app/dto"
)

type PlanListReadQuery struct {
	SolutionID string
	IsActive   *bool
	PublicOnly bool
	// ActiveCyclesOnly menyembunyikan siklus nonaktif.
	ActiveCyclesOnly bool
	Search           *string // code / name
	dto.PaginationParams
}

// AssignedBenefitReadItem adalah nilai benefit pada plan / add-on beserta info benefit-nya.
type AssignedBenefitReadItem struct {
	BenefitID           string
	Code                string
	Name                string
	ValueType           string
	AggregationStrategy string
	Unit                *string
	Metering            string
	Value               json.RawMessage
}

type PlanQueryReadModel interface {
	ListPlans(ctx context.Context, q PlanListReadQuery) ([]dto.PlanResponse, dto.Meta, error)
	// ListPlanBenefits mengembalikan semua benefit plan, urut code (tanpa pagination — jumlahnya kecil).
	ListPlanBenefits(ctx context.Context, planID string) ([]AssignedBenefitReadItem, error)
}
