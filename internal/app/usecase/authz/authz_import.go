package authz

import (
	"context"

	"platform-service/internal/app/principal"
	"platform-service/internal/domain/authz/constant"
)

// AssignForImport memberi role ke member hasil impor solution (usecase solutionimport) lewat jalur
// pemberian biasa: kunci member, gate langganan, kursi (SeatReserver sebelum kunci role), nilai scope,
// event, dan role turunan company_admin. Dipanggil di dalam transaksi impor; pelaku impor (token
// service milik solution / platform admin) dikecualikan dari EnsureCanGrant seperti jalur biasa.
// Kombinasi role + nilai scope yang sudah ada (mis. role turunan company_admin owner) bukan kesalahan:
// created = false dan id kosong.
func (uc *AuthzUseCase) AssignForImport(ctx context.Context, actor *principal.Principal, companyID, userID, roleID string,
	values, labels map[string]string) (id string, created bool, err error) {
	if err := uc.lockMember(ctx, companyID, userID); err != nil {
		return "", false, err
	}
	r, err := uc.roleForAssign(ctx, actor, companyID, roleID)
	if err != nil {
		return "", false, err
	}
	if err := uc.deps.Seats.Reserve(ctx, companyID, r.SolutionID, userID); err != nil {
		return "", false, err
	}
	a, created, err := uc.assign(ctx, actor, companyID, userID, r, values, labels)
	if err != nil || !created {
		return "", false, err
	}
	return a.ID, true, nil
}

// RevokeForImport mencabut penugasan milik impor yang tidak ada lagi di bundle, lewat jalur pencabutan
// biasa (kunci member, event). Sudah tidak ada (dicabut di platform, member dikeluarkan) → false.
// Penugasan company lain tidak disentuh.
func (uc *AuthzUseCase) RevokeForImport(ctx context.Context, actor *principal.Principal, companyID, assignmentID string) (bool, error) {
	a, err := uc.deps.Assignments.FindByID(ctx, assignmentID)
	if err != nil {
		if isDomainCode(err, constant.CodeAssignmentNotFound) {
			return false, nil
		}
		return false, err
	}
	if a.CompanyID != companyID {
		return false, nil
	}
	if err := uc.lockMemberIfAny(ctx, a.CompanyID, a.UserID); err != nil {
		return false, err
	}
	current, err := uc.deps.Assignments.FindByID(ctx, assignmentID)
	if err != nil {
		if isDomainCode(err, constant.CodeAssignmentNotFound) {
			return false, nil
		}
		return false, err
	}
	return true, uc.revoke(ctx, actor, current)
}
