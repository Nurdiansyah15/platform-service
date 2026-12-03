// Package event mendefinisikan event outbox organisasi (spec §2.9).
package event

import "time"

const (
	TypeCompanyCreated       = "company.created"
	TypeCompanyUpdated       = "company.updated"
	TypeBranchCreated        = "branch.created"
	TypeBranchUpdated        = "branch.updated"
	TypeBranchDeleted        = "branch.deleted"
	TypeCompanyMemberAdded   = "company_member.added"
	TypeCompanyMemberUpdated = "company_member.updated"
	TypeCompanyMemberRemoved = "company_member.removed"
	// solution_branch.* — cabang mulai / berhenti aktif di solution ber-batas cabang (dikirim ke solution itu saja).
	TypeSolutionBranchActivated   = "solution_branch.activated"
	TypeSolutionBranchDeactivated = "solution_branch.deactivated"
)

type CompanyPayload struct {
	ID        string    `json:"id"`
	Slug      string    `json:"slug"`
	Name      string    `json:"name"`
	Status    string    `json:"status"`
	Timezone  *string   `json:"timezone"`
	UpdatedAt time.Time `json:"updated_at"`
}

type BranchPayload struct {
	ID        string    `json:"id"`
	CompanyID string    `json:"company_id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	Status    string    `json:"status"`
	Timezone  *string   `json:"timezone"`
	UpdatedAt time.Time `json:"updated_at"`
}

// CompanyMemberPayload adalah payload company_member.* (dikirim ke webhook).
type CompanyMemberPayload struct {
	CompanyID string    `json:"company_id"`
	UserID    string    `json:"user_id"`
	Status    string    `json:"status"`
	JoinedAt  time.Time `json:"joined_at"`
}

// SolutionBranchPayload adalah payload solution_branch.*. ActivatedBy kosong = sistem; ActivatedAt kosong
// pada deactivated.
type SolutionBranchPayload struct {
	CompanyID   string     `json:"company_id"`
	SolutionID  string     `json:"solution_id"`
	BranchID    string     `json:"branch_id"`
	ActivatedAt *time.Time `json:"activated_at"`
	ActivatedBy *string    `json:"activated_by"`
}
