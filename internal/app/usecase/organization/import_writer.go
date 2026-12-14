package organization

import (
	"context"
	"time"

	"platform-service/internal/app/port"
	auditconstant "platform-service/internal/domain/audit/constant"
	"platform-service/internal/domain/organization/constant"
	"platform-service/internal/domain/organization/entity"
	"platform-service/internal/domain/organization/event"
	"platform-service/internal/domain/organization/valueobject"
	userentity "platform-service/internal/domain/user/entity"
)

// ImportWriter menulis company, cabang, dan keanggotaan hasil impor solution (usecase solutionimport)
// dengan event dan audit yang sama dengan jalur biasa. Semua method dipanggil di dalam transaksi impor;
// pemeriksaan hak dan validasi data dilakukan pemanggil.
type ImportWriter struct {
	deps OrganizationDeps
}

func NewImportWriter(deps OrganizationDeps) *ImportWriter {
	return &ImportWriter{deps: deps}
}

// CreateCompany menyimpan company baru. Pembuat tidak menjadi member; owner diberi company_admin
// oleh pemanggil.
func (w *ImportWriter) CreateCompany(ctx context.Context, c *entity.Company) error {
	if err := w.deps.Companies.Save(ctx, c); err != nil {
		return err
	}
	return w.deps.Outbox.Append(ctx, companyEvent(event.TypeCompanyCreated, c))
}

// CreateBranch menyimpan cabang baru. Aktivasi di solution ber-batas cabang diatur pemanggil setelah
// langganan dibuat (company baru belum berlangganan apa pun).
func (w *ImportWriter) CreateBranch(ctx context.Context, b *entity.Branch) error {
	if err := w.deps.Branches.Save(ctx, b); err != nil {
		return err
	}
	return w.deps.Outbox.Append(ctx, branchEvent(event.TypeBranchCreated, b))
}

// CreateAccountMember membuat akun baru beserta keanggotaannya (seperti CompanyMemberUseCase.CreateUser).
// Hash password impor tidak dicatat di password_history: bukan password baru.
func (w *ImportWriter) CreateAccountMember(ctx context.Context, u *userentity.User, m *entity.CompanyMember) error {
	if err := w.deps.Users.Save(ctx, u); err != nil {
		return err
	}
	if err := w.deps.Members.Save(ctx, m); err != nil {
		return err
	}
	if err := w.deps.Audit.Record(ctx, port.AuditEntry{
		Action: auditconstant.ActionUserCreated, CompanyID: &m.CompanyID, TargetType: auditconstant.TargetUser, TargetID: u.ID,
	}); err != nil {
		return err
	}
	return w.deps.Outbox.Append(ctx, memberAddedEvent(m))
}

// AddMember menautkan akun yang sudah ada sebagai member company.
func (w *ImportWriter) AddMember(ctx context.Context, m *entity.CompanyMember) error {
	if err := w.deps.Members.Save(ctx, m); err != nil {
		return err
	}
	return w.deps.Outbox.Append(ctx, memberAddedEvent(m))
}

// LockCompany mengunci baris company lalu memuatnya (jalan ulang impor). Urutan kunci sama dengan
// CompanyUseCase.Update: role company_admin (pemanggil) → company.
func (w *ImportWriter) LockCompany(ctx context.Context, id string) (*entity.Company, error) {
	if err := w.deps.Companies.Lock(ctx, id); err != nil {
		return nil, err
	}
	return w.deps.Companies.FindByID(ctx, id)
}

// UpdateCompany menyimpan perubahan nama / zona waktu company (bukan status).
func (w *ImportWriter) UpdateCompany(ctx context.Context, c *entity.Company) error {
	if err := w.deps.Companies.Save(ctx, c); err != nil {
		return err
	}
	return w.deps.Outbox.Append(ctx, companyEvent(event.TypeCompanyUpdated, c))
}

// FindBranch memuat cabang; terhapus → CodeBranchNotFound.
func (w *ImportWriter) FindBranch(ctx context.Context, id string) (*entity.Branch, error) {
	return w.deps.Branches.FindByID(ctx, id)
}

// UpdateBranch menyimpan perubahan cabang seperti BranchUseCase.Update.
func (w *ImportWriter) UpdateBranch(ctx context.Context, b *entity.Branch) error {
	if err := w.deps.Branches.Save(ctx, b); err != nil {
		return err
	}
	return w.deps.Outbox.Append(ctx, branchEvent(event.TypeBranchUpdated, b))
}

// MemberForUpdate memuat dan mengunci keanggotaan; tidak ada → CodeMemberNotFound.
func (w *ImportWriter) MemberForUpdate(ctx context.Context, companyID, userID string) (*entity.CompanyMember, error) {
	return w.deps.Members.FindForUpdate(ctx, companyID, userID)
}

// SaveMemberStatus menyimpan perubahan status member dengan akibat yang sama dengan jalur biasa
// (saveStatus). Pemanggil wajib lebih dulu memanggil CompanyAdminGranter.EnsureNotLast bila status
// baru menghentikan akses.
func (w *ImportWriter) SaveMemberStatus(ctx context.Context, m *entity.CompanyMember, now time.Time) error {
	return saveMemberStatus(ctx, w.deps, m, now)
}

// BranchesByCode — cabang company yang sudah ada per code (pencocokan mode merge).
func (w *ImportWriter) BranchesByCode(ctx context.Context, companyID string, codes []string) (map[string]*entity.Branch, error) {
	return w.deps.Branches.FindByCodes(ctx, companyID, codes)
}

// CloseCompany menutup company hasil impor yang dibatalkan (revert) lewat akibat yang sama dengan
// perubahan status di CompanyUseCase.Update: sesi dilepas, langganan live dibatalkan, event
// company.updated. Company sudah dikunci pemanggil (LockCompany). Sudah closed = tidak berubah.
func (w *ImportWriter) CloseCompany(ctx context.Context, c *entity.Company, now time.Time) (bool, error) {
	changed, err := c.ChangeStatus(valueobject.CompanyStatusClosed.String(), now)
	if err != nil || !changed {
		return false, err
	}
	if err := w.deps.Companies.Save(ctx, c); err != nil {
		return false, err
	}
	if err := w.deps.Sessions.DetachCompany(ctx, c.ID, nil); err != nil {
		return false, err
	}
	if err := w.deps.Lifecycle.CompanyStatusChanged(ctx, c.ID, c.Status, now); err != nil {
		return false, err
	}
	return true, w.deps.Outbox.Append(ctx, companyEvent(event.TypeCompanyUpdated, c))
}

// DeleteBranch menghapus (soft delete) cabang hasil impor seperti BranchUseCase.Delete: assignment
// ber-scope cabang dan aktivasinya di solution ber-batas cabang ikut dihapus. Sudah terhapus = false.
func (w *ImportWriter) DeleteBranch(ctx context.Context, id string, now time.Time) (bool, error) {
	b, err := w.deps.Branches.FindByID(ctx, id)
	switch {
	case isDomainCode(err, constant.CodeBranchNotFound):
		return false, nil
	case err != nil:
		return false, err
	}
	b.Delete(now)
	if err := w.deps.Branches.Save(ctx, b); err != nil {
		return false, err
	}
	if err := w.deps.RoleAssignments.DeleteByScope(ctx, branchScopeType, b.ID); err != nil {
		return false, err
	}
	if err := w.deps.SolutionBranches.BranchDeleted(ctx, b.ID); err != nil {
		return false, err
	}
	return true, w.deps.Outbox.Append(ctx, branchEvent(event.TypeBranchDeleted, b))
}

// HasOtherMembership — akun masih punya keanggotaan berlaku di company lain.
func (w *ImportWriter) HasOtherMembership(ctx context.Context, userID, companyID string) (bool, error) {
	return w.deps.Members.HasOtherMembership(ctx, userID, companyID)
}
