package authz

import (
	"context"

	"platform-service/internal/app/principal"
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
