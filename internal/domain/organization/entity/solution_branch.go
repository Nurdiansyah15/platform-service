package entity

import "time"

// SolutionBranch — cabang company yang aktif di solution ber-batas cabang (benefit platform.branches
// ber-enforcement hard). Solution lain memakai seluruh cabang company.
type SolutionBranch struct {
	CompanyID   string
	SolutionID  string
	BranchID    string
	ActivatedAt time.Time
	// ActivatedBy — kosong = diaktifkan sistem (cabang baru, langganan baru, solution mulai dibatasi).
	ActivatedBy *string
}

func NewSolutionBranch(companyID, solutionID, branchID string, by *string, now time.Time) *SolutionBranch {
	return &SolutionBranch{CompanyID: companyID, SolutionID: solutionID, BranchID: branchID, ActivatedAt: now.UTC(), ActivatedBy: by}
}
