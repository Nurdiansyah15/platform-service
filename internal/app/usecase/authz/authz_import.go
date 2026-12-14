package authz

import (
	"context"

	"platform-service/internal/app/principal"
	"platform-service/internal/domain/authz/constant"
	roleentity "platform-service/internal/domain/role/entity"
)

// ImportAssignState — hasil yang tetap selama satu transaksi impor, agar pemberian role beruntun tidak
// memuat dan mengunci ulang hal yang sama untuk setiap penugasan: member yang sudah dikunci, user yang
// sudah lolos kursi per solution, dan role yang sudah dikunci (beserta gate, scope_type, permission, dan
// status company_admin-nya). Semua kunci dipegang sampai transaksi selesai, jadi isinya tidak berubah.
// Satu state hanya untuk satu company di satu transaksi; jangan dipakai ulang lintas transaksi.
type ImportAssignState struct {
	members map[string]bool
	seats   map[string]bool
	roles   map[string]*preparedRole
}

func NewImportAssignState() *ImportAssignState {
	return &ImportAssignState{members: map[string]bool{}, seats: map[string]bool{}, roles: map[string]*preparedRole{}}
}

// AssignForImport memberi role ke member hasil impor solution (usecase solutionimport) lewat jalur
// pemberian biasa: kunci member, gate langganan, kursi (SeatReserver sebelum kunci role), nilai scope,
// event, dan role turunan company_admin. Dipanggil di dalam transaksi impor; pelaku impor (token
// service milik solution / platform admin) dikecualikan dari EnsureCanGrant seperti jalur biasa.
// Kombinasi role + nilai scope yang sudah ada (mis. role turunan company_admin owner) bukan kesalahan:
// created = false dan id kosong. Pemeriksaan per penugasan (nilai scope, izin pelaku, unik) selalu
// dijalankan; yang sudah ada di st tidak dimuat ulang.
func (uc *AuthzUseCase) AssignForImport(ctx context.Context, st *ImportAssignState, actor *principal.Principal, companyID, userID, roleID string,
	values, labels map[string]string) (id string, created bool, err error) {
	if !st.members[userID] {
		if err := uc.lockMember(ctx, companyID, userID); err != nil {
			return "", false, err
		}
		st.members[userID] = true
	}
	p := st.roles[roleID]
	var r *roleentity.Role
	if p != nil {
		r = p.role
	} else if r, err = uc.roleForAssign(ctx, actor, companyID, roleID); err != nil {
		return "", false, err
	}
	// Kursi sebelum kunci role, seperti jalur biasa.
	seat := r.SolutionID + "|" + userID
	if !st.seats[seat] {
		if err := uc.deps.Seats.Reserve(ctx, companyID, r.SolutionID, userID); err != nil {
			return "", false, err
		}
		st.seats[seat] = true
	}
	if p == nil {
		if p, err = uc.prepareRole(ctx, r); err != nil {
			return "", false, err
		}
		st.roles[roleID] = p
	}
	a, created, err := uc.assignPrepared(ctx, actor, companyID, userID, p, values, labels)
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
