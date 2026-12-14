package organization

import (
	"context"

	"platform-service/internal/app/port"
	auditconstant "platform-service/internal/domain/audit/constant"
	"platform-service/internal/domain/organization/entity"
	"platform-service/internal/domain/organization/event"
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
