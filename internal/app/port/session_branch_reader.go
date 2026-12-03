package port

import (
	"context"

	sessionservice "platform-service/internal/domain/authsession/service"
)

// SessionBranchOption adalah satu cabang aktif company untuk pemilih cabang sesi.
type SessionBranchOption struct {
	ID   string
	Code string
	Name string
}

// SessionBranchReader membaca dasar pemilihan cabang aktif sesi (claim bid).
type SessionBranchReader interface {
	// BranchGrants: assignment user di company untuk role solution sesi, ditambah role
	// company_admin solution console (selalu semua cabang).
	BranchGrants(ctx context.Context, companyID, userID, solutionID, consoleSolutionCode string) (sessionservice.BranchGrants, error)
	// ActiveBranches: cabang company yang belum dihapus dan berstatus active, urut nama. Solution
	// ber-batas cabang: hanya cabang yang aktif di solution itu (solution_branches).
	ActiveBranches(ctx context.Context, companyID, solutionID string) ([]SessionBranchOption, error)
}
