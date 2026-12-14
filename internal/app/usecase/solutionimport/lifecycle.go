package solutionimport

import (
	"context"
	"time"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	"platform-service/internal/app/principal"
	auditconstant "platform-service/internal/domain/audit/constant"
	authzconstant "platform-service/internal/domain/authz/constant"
	domainerr "platform-service/internal/domain/errors"
	orgconstant "platform-service/internal/domain/organization/constant"
	orgvo "platform-service/internal/domain/organization/valueobject"
	"platform-service/internal/domain/solutionimport/constant"
	"platform-service/internal/domain/solutionimport/entity"
	vo "platform-service/internal/domain/solutionimport/valueobject"
)

// Siklus hidup impor (docs/domain/solution-import.md#siklus-hidup): complete menutup impor (bundle baru
// ditolak, platform menjadi sumber kebenaran); revert membatalkan impor yang belum completed selama
// company belum diubah di luar impor.

// Complete menandai impor selesai: hanya bundle identik (replay) yang masih diterima. Idempotent.
//
// Required — auth: user (platform admin) atau service milik solution | scope: org:import
func (uc *ImportUseCase) Complete(ctx context.Context, actor *principal.Principal, solutionID, importID string) (*dto.ImportResponse, error) {
	if _, err := uc.authorize(ctx, actor, solutionID); err != nil {
		return nil, err
	}
	var resp *dto.ImportResponse
	err := uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		i, err := uc.lockImport(ctx, solutionID, importID)
		if err != nil {
			return err
		}
		changed, err := i.Complete(dbTime(uc.now()))
		if err != nil {
			return err
		}
		if changed {
			if err := uc.deps.Imports.Update(ctx, i); err != nil {
				return err
			}
			if err := uc.audit(ctx, auditconstant.ActionImportCompleted, i, nil); err != nil {
				return err
			}
		}
		resp, err = uc.response(ctx, i)
		return err
	})
	if err != nil {
		return nil, mapImportError(err)
	}
	return resp, nil
}

// Revert membatalkan impor applied. Mode create: member dikeluarkan, company ditutup (langganan ikut
// dibatalkan). Mode merge: hanya yang ditambahkan impor yang dicabut (penugasan, keanggotaan baru,
// cabang / role origin created, langganan yang dibuat impor). Akun yang dibuat impor tanpa keanggotaan
// lain dinonaktifkan; pemetaan ref dilepas. Company yang sudah berubah di luar impor → 409
// IMPORT_REVERT_BLOCKED. Idempotent.
//
// Required — auth: user (platform admin) | scope: -
func (uc *ImportUseCase) Revert(ctx context.Context, actor *principal.Principal, solutionID, importID string) (*dto.ImportResponse, error) {
	if !isPlatformAdmin(actor) {
		return nil, mapImportError(domainerr.New(constant.CodeImportForbidden))
	}
	if _, err := uc.authorize(ctx, actor, solutionID); err != nil {
		return nil, err
	}
	var resp *dto.ImportResponse
	err := uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		i, err := uc.lockImport(ctx, solutionID, importID)
		if err != nil {
			return err
		}
		if i.Status == entity.StatusReverted {
			resp, err = uc.response(ctx, i)
			return err
		}
		if i.Status == entity.StatusCompleted {
			return domainerr.New(constant.CodeImportAlreadyCompleted)
		}
		counts, err := newReverter(uc, actor, i).run(ctx)
		if err != nil {
			return err
		}
		if _, err := i.Revert(dbTime(uc.now())); err != nil {
			return err
		}
		if err := uc.deps.Imports.Update(ctx, i); err != nil {
			return err
		}
		if err := uc.audit(ctx, auditconstant.ActionImportReverted, i, map[string]any{"counts": counts}); err != nil {
			return err
		}
		if resp, err = uc.response(ctx, i); err != nil {
			return err
		}
		resp.RevertCounts = counts
		return nil
	})
	if err != nil {
		return nil, mapImportError(err)
	}
	return resp, nil
}

// List — riwayat impor solution, terbaru lebih dulu.
//
// Required — auth: user (platform admin) atau service milik solution | scope: org:import
func (uc *ImportUseCase) List(ctx context.Context, actor *principal.Principal, solutionID string, q dto.ListImportQuery) ([]dto.ImportListItem, dto.Meta, error) {
	if _, err := uc.authorize(ctx, actor, solutionID); err != nil {
		return nil, dto.Meta{}, err
	}
	items, meta, err := uc.deps.Query.List(ctx, port.ImportListReadQuery{
		SolutionID: solutionID, Status: q.Status, CompanyID: q.CompanyID, PaginationParams: q.PaginationParams,
	})
	if err != nil {
		return nil, dto.Meta{}, mapImportError(err)
	}
	return items, meta, nil
}

// Refs — pemetaan ref impor (termasuk penugasan). Impor yang sudah di-revert tidak punya pemetaan.
//
// Required — auth: user (platform admin) atau service milik solution | scope: org:import
func (uc *ImportUseCase) Refs(ctx context.Context, actor *principal.Principal, solutionID, importID string, q dto.ListImportRefQuery) ([]dto.ImportRefItem, dto.Meta, error) {
	if _, err := uc.authorize(ctx, actor, solutionID); err != nil {
		return nil, dto.Meta{}, err
	}
	if _, err := uc.deps.Imports.FindByID(ctx, solutionID, importID); err != nil {
		return nil, dto.Meta{}, mapImportError(err)
	}
	items, meta, err := uc.deps.Query.ListRefs(ctx, port.ImportRefListReadQuery{
		ImportID: importID, EntityType: q.EntityType, PaginationParams: q.PaginationParams,
	})
	if err != nil {
		return nil, dto.Meta{}, mapImportError(err)
	}
	return items, meta, nil
}

// lockImport memuat impor, mengambil kunci impornya (agar tidak berbarengan dengan apply untuk kunci yang
// sama), lalu memuat ulang baris impor dengan FOR UPDATE.
func (uc *ImportUseCase) lockImport(ctx context.Context, solutionID, importID string) (*entity.Import, error) {
	i, err := uc.deps.Imports.FindByID(ctx, solutionID, importID)
	if err != nil {
		return nil, err
	}
	if err := uc.deps.Imports.Lock(ctx, solutionID, i.SourceInstance, i.CompanyRef); err != nil {
		return nil, err
	}
	return uc.deps.Imports.FindByIDForUpdate(ctx, solutionID, importID)
}

func (uc *ImportUseCase) audit(ctx context.Context, action string, i *entity.Import, extra map[string]any) error {
	meta := map[string]any{"import_id": i.ID, "mode": string(i.Mode), "source_system": i.SourceSystem,
		"source_instance": i.SourceInstance, "company_ref": i.CompanyRef}
	for k, v := range extra {
		meta[k] = v
	}
	companyID, solutionID := i.CompanyID, i.SolutionID
	return uc.deps.Audit.Record(ctx, port.AuditEntry{
		Action: action, CompanyID: &companyID, SolutionID: &solutionID,
		TargetType: auditconstant.TargetImport, TargetID: i.ID, Metadata: meta,
	})
}

// dbTime — presisi kolom timestamptz (mikrodetik), agar respons sama dengan yang dibaca ulang.
func dbTime(t time.Time) time.Time { return t.UTC().Truncate(time.Microsecond) }

// reverter — isi transaksi revert.
type reverter struct {
	uc     *ImportUseCase
	actor  *principal.Principal
	imp    *entity.Import
	now    time.Time
	refs   map[entity.EntityType][]*entity.ExternalRef
	counts map[string]int
}

func newReverter(uc *ImportUseCase, actor *principal.Principal, i *entity.Import) *reverter {
	return &reverter{uc: uc, actor: actor, imp: i, now: uc.now(), refs: map[entity.EntityType][]*entity.ExternalRef{}, counts: map[string]int{}}
}

func (r *reverter) run(ctx context.Context) (map[string]int, error) {
	d := r.uc.deps
	// Urutan kunci sama dengan apply: role company_admin → company.
	if _, err := d.CompanyAdmin.LockCompanyAdminRole(ctx); err != nil {
		return nil, err
	}
	company, err := d.Org.LockCompany(ctx, r.imp.CompanyID)
	if err != nil {
		return nil, err
	}
	foreign, err := d.Imports.HasForeignEvents(ctx, company.ID, r.imp.ID, r.imp.CreatedAt)
	if err != nil {
		return nil, err
	}
	if foreign {
		return nil, domainerr.New(constant.CodeImportRevertBlocked)
	}
	all, err := d.Refs.FindByImport(ctx, r.imp.ID)
	if err != nil {
		return nil, err
	}
	for _, ref := range all {
		r.refs[ref.EntityType] = append(r.refs[ref.EntityType], ref)
	}
	ctx = port.WithEventOrigin(ctx, port.EventOrigin{Origin: port.EventOriginImport, ImportID: r.imp.ID})

	if r.imp.Mode == vo.ModeMerge {
		err = r.revertMerge(ctx)
	} else {
		err = r.revertCreate(ctx)
		if err == nil {
			var closed bool
			if closed, err = d.Org.CloseCompany(ctx, company, r.now); closed {
				r.counts["company_closed"]++
			}
		}
	}
	if err != nil {
		return nil, err
	}
	if err := r.deactivateCreatedUsers(ctx); err != nil {
		return nil, err
	}
	if err := d.Refs.ReleaseByImport(ctx, r.imp.ID); err != nil {
		return nil, err
	}
	return r.counts, nil
}

// revertCreate — company dibuat impor: semua member hasil impor dikeluarkan (role ikut terhapus) sebelum
// company ditutup. company_admin terakhir boleh hilang karena company ikut ditutup.
func (r *reverter) revertCreate(ctx context.Context) error {
	for _, ref := range r.refs[entity.EntityUser] {
		if err := r.removeMember(ctx, ref.PlatformID, false); err != nil {
			return err
		}
	}
	return nil
}

// revertMerge — company sudah ada sebelum impor: hanya yang ditambahkan impor yang dicabut.
func (r *reverter) revertMerge(ctx context.Context) error {
	d := r.uc.deps
	for _, ref := range r.refs[entity.EntityAssignment] {
		revoked, err := d.Assigner.RevokeForImport(ctx, r.actor, r.imp.CompanyID, ref.PlatformID)
		if err != nil {
			return err
		}
		if revoked {
			r.counts["assignments_removed"]++
		}
	}
	for _, ref := range r.refs[entity.EntityUser] {
		// Keanggotaan yang ditambahkan impor punya hash member_status; akun yang sudah member company
		// sebelum impor ditautkan tanpa hash dan tidak disentuh.
		if _, added := ref.AppliedHashes["member_status"]; !added {
			continue
		}
		if err := r.removeMember(ctx, ref.PlatformID, true); err != nil {
			return err
		}
	}
	for _, ref := range r.refs[entity.EntityRole] {
		if ref.Origin != entity.OriginCreated {
			continue
		}
		deleted, err := d.RoleWriter.DeleteCompanyRoleForImport(ctx, ref.PlatformID)
		if err != nil {
			return err
		}
		if deleted {
			r.counts["roles_deleted"]++
		}
	}
	for _, ref := range r.refs[entity.EntityBranch] {
		if ref.Origin != entity.OriginCreated {
			continue
		}
		deleted, err := d.Org.DeleteBranch(ctx, ref.PlatformID, r.now)
		if err != nil {
			return err
		}
		if deleted {
			r.counts["branches_deleted"]++
		}
	}
	for _, ref := range r.refs[entity.EntityCompany] {
		if ref.AppliedHashes["subscription"] == "" {
			continue
		}
		canceled, err := d.Subscriptions.CancelForImport(ctx, r.imp.CompanyID, r.imp.SolutionID, r.now)
		if err != nil {
			return err
		}
		if canceled {
			r.counts["subscription_canceled"]++
		}
	}
	return nil
}

// removeMember mengeluarkan member lewat jalur status biasa (role company ikut terhapus). guardLast:
// company tetap hidup, jadi company_admin aktif terakhir tidak boleh hilang.
func (r *reverter) removeMember(ctx context.Context, userID string, guardLast bool) error {
	d := r.uc.deps
	m, err := d.Org.MemberForUpdate(ctx, r.imp.CompanyID, userID)
	switch {
	case isDomainCode(err, orgconstant.CodeMemberNotFound):
		return nil
	case err != nil:
		return err
	case m.IsRemoved():
		return nil
	}
	if guardLast {
		if err := d.CompanyAdmin.EnsureNotLast(ctx, r.imp.CompanyID, userID); err != nil {
			if isDomainCode(err, authzconstant.CodeLastCompanyAdmin) {
				return domainerr.New(constant.CodeImportRevertBlocked)
			}
			return err
		}
	}
	if _, err := m.ChangeStatus(string(orgvo.MemberStatusInactive), true); err != nil {
		return err
	}
	if err := d.Org.SaveMemberStatus(ctx, m, r.now); err != nil {
		return err
	}
	r.counts["members_removed"]++
	return nil
}

// deactivateCreatedUsers menonaktifkan akun yang dibuat impor bila tidak punya keanggotaan berlaku di
// company lain (akun yang ditautkan tidak pernah disentuh).
func (r *reverter) deactivateCreatedUsers(ctx context.Context) error {
	d := r.uc.deps
	for _, ref := range r.refs[entity.EntityUser] {
		if ref.Origin != entity.OriginCreated {
			continue
		}
		other, err := d.Org.HasOtherMembership(ctx, ref.PlatformID, r.imp.CompanyID)
		if err != nil {
			return err
		}
		if other {
			continue
		}
		deactivated, err := d.Accounts.DeactivateForImport(ctx, ref.PlatformID)
		if err != nil {
			return err
		}
		if deactivated {
			r.counts["users_deactivated"]++
		}
	}
	return nil
}
