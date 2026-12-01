package organization

import (
	"context"
	"time"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	"platform-service/internal/app/principal"
	auditconstant "platform-service/internal/domain/audit/constant"
	authzconstant "platform-service/internal/domain/authz/constant"
	authzservice "platform-service/internal/domain/authz/service"
	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/organization/constant"
	"platform-service/internal/domain/organization/entity"
	"platform-service/internal/domain/organization/service"
	"platform-service/internal/domain/organization/valueobject"
	userconstant "platform-service/internal/domain/user/constant"
	userentity "platform-service/internal/domain/user/entity"
	userservice "platform-service/internal/domain/user/service"
)

type CompanyMemberUseCase struct {
	deps   OrganizationDeps
	access *service.AccessPolicy
	now    func() time.Time
}

func NewCompanyMemberUseCase(deps OrganizationDeps) *CompanyMemberUseCase {
	return &CompanyMemberUseCase{deps: deps, access: service.NewAccessPolicy(deps.Members, deps.Companies, deps.Gate), now: time.Now}
}

// List menampilkan member company beserta data user.
//
// Required — auth: user (platform admin, atau member active dengan cid = companyId) | scope: -
func (uc *CompanyMemberUseCase) List(ctx context.Context, actor *principal.Principal, companyID string, req dto.ListCompanyMemberQuery) ([]dto.CompanyMemberResponse, dto.Meta, error) {
	if err := uc.ensureCompany(ctx, actor, companyID); err != nil {
		return nil, dto.Meta{}, err
	}
	if len(req.UserIDs) > 0 && req.Limit == nil {
		n := len(req.UserIDs)
		req.Limit = &n
	}
	items, meta, err := uc.deps.CompanyQuery.ListMembers(ctx, port.CompanyMemberListReadQuery{
		CompanyID: companyID, Status: req.Status, Search: req.Search, SearchPhone: uc.searchPhone(req.Search), UserIDs: req.UserIDs, PaginationParams: req.PaginationParams,
	})
	if err != nil {
		return nil, dto.Meta{}, mapCompanyDomainError(err)
	}
	out := make([]dto.CompanyMemberResponse, 0, len(items))
	for _, it := range items {
		out = append(out, dto.CompanyMemberResponse{
			CompanyID: companyID, UserID: it.UserID, Email: it.Email, Phone: it.Phone, Username: it.Username, Name: it.Name, Status: it.Status, JoinedAt: it.JoinedAt,
			RoleCount: it.RoleCount, InvitationExpiresAt: it.InvitationExpiresAt, HasPassword: it.HasPassword,
		})
	}
	return out, meta, nil
}

// Add mengundang user terdaftar ke company: aktif setelah diterima pemilik akun. Platform admin
// boleh langsung mengaktifkan. Member inactive diundang ulang.
//
// Required — auth: user (platform admin, atau member dengan permission member.manage) atau service | scope: users:write
func (uc *CompanyMemberUseCase) Add(ctx context.Context, actor *principal.Principal, companyID string, req dto.AddCompanyMemberRequest, locale string) (*dto.CompanyMemberResponse, error) {
	if err := uc.ensureMemberAdmin(ctx, actor, companyID); err != nil {
		return nil, err
	}
	company, err := uc.deps.Companies.FindByID(ctx, companyID)
	if err != nil {
		return nil, mapCompanyDomainError(err)
	}
	u, err := uc.resolveUser(ctx, req)
	if err != nil {
		return nil, mapCompanyDomainError(err)
	}
	status := req.Status
	if !isPlatformAdmin(actor) {
		status = valueobject.MemberStatusInvited.String()
	}

	now := uc.now()
	var m *entity.CompanyMember
	err = uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		existing, err := uc.deps.Members.FindForUpdate(ctx, companyID, u.ID)
		switch {
		case err == nil:
			if err := existing.Rejoin(status, now); err != nil {
				return err
			}
			m = existing
		case isDomainCode(err, constant.CodeMemberNotFound):
			if m, err = entity.NewCompanyMember(companyID, u.ID, status, now); err != nil {
				return err
			}
		default:
			return err
		}
		if m.IsInvited() {
			if err := m.Invite(inviterOf(actor), uc.deps.InvitationTTL, now); err != nil {
				return err
			}
		}
		if err := uc.deps.Members.Save(ctx, m); err != nil {
			return err
		}
		if m.IsInvited() {
			if err := uc.deps.Accounts.SendInvitation(ctx, u, company.Name, locale); err != nil {
				return err
			}
		}
		return uc.deps.Outbox.Append(ctx, memberAddedEvent(m))
	})
	if err != nil {
		return nil, mapCompanyDomainError(err)
	}
	resp := toMemberResponse(m, u)
	return &resp, nil
}

// memberCandidateLimit — jumlah maksimal hasil pencarian kandidat member.
const memberCandidateLimit = 10

// Candidates mencari user terdaftar (active) yang bisa ditambahkan sebagai member: cocok
// email / nama dan belum member active / invited. Hasil dibatasi dan hanya berisi data minimal.
//
// Required — auth: user (platform admin, atau member dengan permission member.manage) atau service | scope: users:write
func (uc *CompanyMemberUseCase) Candidates(ctx context.Context, actor *principal.Principal, companyID string, req dto.MemberCandidateQuery) ([]dto.MemberCandidateResponse, error) {
	if err := uc.ensureMemberAdmin(ctx, actor, companyID); err != nil {
		return nil, err
	}
	items, err := uc.deps.CompanyQuery.SearchMemberCandidates(ctx, companyID, req.Search, uc.deps.Identifiers.NormalizePhone(req.Search), memberCandidateLimit)
	if err != nil {
		return nil, mapCompanyDomainError(err)
	}
	return items, nil
}

// Get mengambil satu member company beserta data user.
//
// Required — auth: user (platform admin, atau member active dengan cid = companyId) atau service | scope: users:read
func (uc *CompanyMemberUseCase) Get(ctx context.Context, actor *principal.Principal, companyID, userID string) (*dto.CompanyMemberResponse, error) {
	if err := uc.ensureCompany(ctx, actor, companyID); err != nil {
		return nil, err
	}
	m, err := uc.deps.Members.Find(ctx, companyID, userID)
	if err != nil {
		return nil, mapCompanyDomainError(err)
	}
	u, err := uc.deps.Users.FindByID(ctx, userID)
	if err != nil {
		return nil, mapCompanyDomainError(err)
	}
	resp := toMemberResponse(m, u)
	return &resp, nil
}

// CreateUser membuat akun user baru lalu menjadikannya member company dalam satu transaksi. Tanpa
// password, akun diaktivasi lewat tautan sekali pakai. Identifier sudah terdaftar → 409; undang
// lewat Add.
//
// Required — auth: user (platform admin, atau member dengan permission member.manage) atau service | scope: users:write
func (uc *CompanyMemberUseCase) CreateUser(ctx context.Context, actor *principal.Principal, companyID string, req dto.CreateCompanyUserRequest, locale string) (*dto.MemberActivationResponse, error) {
	if err := uc.ensureMemberAdmin(ctx, actor, companyID); err != nil {
		return nil, err
	}
	var hash *string
	if req.Password != "" {
		h, err := uc.deps.Passwords.Prepare(ctx, nil, req.Password)
		if err != nil {
			return nil, mapCompanyDomainError(err)
		}
		hash = &h
	}
	now := uc.now()
	ids, err := uc.deps.Identifiers.Build(userservice.Change{Email: req.Email, Phone: req.Phone, Username: req.Username})
	if err != nil {
		return nil, mapCompanyDomainError(err)
	}
	u, err := userentity.NewUser(userentity.NewUserParams{Identifiers: ids, Name: req.Name, PasswordHash: hash}, now)
	if err != nil {
		return nil, mapCompanyDomainError(err)
	}
	m, err := entity.NewCompanyMember(companyID, u.ID, req.Status, now)
	if err != nil {
		return nil, mapCompanyDomainError(err)
	}
	m.CreatedAccount = true
	if m.IsInvited() {
		if err := m.Invite(inviterOf(actor), uc.deps.InvitationTTL, now); err != nil {
			return nil, mapCompanyDomainError(err)
		}
	}
	var resp dto.MemberActivationResponse
	err = uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		if err := uc.deps.Users.Save(ctx, u); err != nil {
			return err
		}
		if err := uc.deps.Members.Save(ctx, m); err != nil {
			return err
		}
		if err := uc.deps.Audit.Record(ctx, port.AuditEntry{
			Action: auditconstant.ActionUserCreated, CompanyID: &companyID, TargetType: auditconstant.TargetUser, TargetID: u.ID,
		}); err != nil {
			return err
		}
		if hash != nil {
			if err := uc.deps.Passwords.Record(ctx, u.ID, *hash, now); err != nil {
				return err
			}
		} else {
			var err error
			if resp.Activation, err = uc.deps.Accounts.IssueActivation(ctx, actor, u, companyID, req.ActivationDelivery, locale); err != nil {
				return err
			}
		}
		return uc.deps.Outbox.Append(ctx, memberAddedEvent(m))
	})
	if err != nil {
		return nil, mapCompanyDomainError(err)
	}
	resp.CompanyMemberResponse = toMemberResponse(m, u)
	return &resp, nil
}

// Update mengubah status member: suspended = akses dihentikan dengan role dipertahankan; inactive =
// dikeluarkan beserta role-nya (spec §8.2). Mengaktifkan dari invited / inactive butuh persetujuan
// pemilik akun, kecuali oleh platform admin.
//
// Required — auth: user (platform admin, atau member dengan permission member.manage) atau service | scope: users:write
func (uc *CompanyMemberUseCase) Update(ctx context.Context, actor *principal.Principal, companyID, userID string, req dto.UpdateCompanyMemberRequest) (*dto.CompanyMemberResponse, error) {
	a := accessorOf(actor)
	if req.Status != valueobject.MemberStatusActive.String() {
		a = a.WithoutGate() // menghentikan akses tidak terhalang gate
	}
	if err := uc.ensureMemberAdminAs(ctx, actor, a, companyID); err != nil {
		return nil, err
	}
	return uc.changeStatus(ctx, actor, companyID, userID, req.Status)
}

// Remove mengeluarkan member: status inactive + hapus role assignment user di company ini.
// Idempotent untuk member yang sudah inactive.
//
// Required — auth: user (platform admin, atau member dengan permission member.manage) atau service | scope: users:write
func (uc *CompanyMemberUseCase) Remove(ctx context.Context, actor *principal.Principal, companyID, userID string) error {
	if err := uc.ensureMemberAdminAs(ctx, actor, accessorOf(actor).WithoutGate(), companyID); err != nil {
		return err
	}
	_, err := uc.changeStatus(ctx, actor, companyID, userID, valueobject.MemberStatusInactive.String())
	return err
}

func (uc *CompanyMemberUseCase) changeStatus(ctx context.Context, actor *principal.Principal, companyID, userID, status string) (*dto.CompanyMemberResponse, error) {
	now := uc.now()
	override := isPlatformAdmin(actor)
	var m *entity.CompanyMember
	err := uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		var err error
		if m, err = uc.deps.Members.FindForUpdate(ctx, companyID, userID); err != nil {
			return err
		}
		wasActive := m.IsActive()
		changed, err := m.ChangeStatus(status, override)
		if err != nil || !changed {
			return err
		}
		if !override && wasActive {
			if actor.IsUser() && actor.UserID == userID {
				return domainerr.New(constant.CodeMemberSelfForbidden)
			}
			if err := uc.deps.CompanyAdmin.EnsureNotLast(ctx, companyID, userID); err != nil {
				return err
			}
		}
		if m.IsInvited() {
			if err := m.Invite(inviterOf(actor), uc.deps.InvitationTTL, now); err != nil {
				return err
			}
		}
		return uc.saveStatus(ctx, m, now)
	})
	if err != nil {
		return nil, mapCompanyDomainError(err)
	}

	u, err := uc.deps.Users.FindByID(ctx, userID)
	if err != nil {
		return nil, mapCompanyDomainError(err)
	}
	resp := toMemberResponse(m, u)
	return &resp, nil
}

// ensureMemberAdmin — ensureCompany + permission platform member.manage.
func (uc *CompanyMemberUseCase) ensureMemberAdmin(ctx context.Context, actor *principal.Principal, companyID string) error {
	return uc.ensureMemberAdminAs(ctx, actor, accessorOf(actor), companyID)
}

func (uc *CompanyMemberUseCase) ensureMemberAdminAs(ctx context.Context, actor *principal.Principal, a service.Accessor, companyID string) error {
	if err := uc.ensureCompanyAs(ctx, a, companyID); err != nil {
		return err
	}
	return ensurePermission(ctx, uc.deps.Admin, actor, companyID, authzconstant.PermMemberManage, authzservice.CompanyScope(companyID))
}

// ensureCompany memeriksa hak akses lalu memastikan company ada.
func (uc *CompanyMemberUseCase) ensureCompany(ctx context.Context, actor *principal.Principal, companyID string) error {
	return uc.ensureCompanyAs(ctx, accessorOf(actor), companyID)
}

func (uc *CompanyMemberUseCase) ensureCompanyAs(ctx context.Context, a service.Accessor, companyID string) error {
	if err := uc.access.EnsureCanAccess(ctx, a, companyID); err != nil {
		return mapCompanyDomainError(err)
	}
	if _, err := uc.deps.Companies.FindByID(ctx, companyID); err != nil {
		return mapCompanyDomainError(err)
	}
	return nil
}

func (uc *CompanyMemberUseCase) resolveUser(ctx context.Context, req dto.AddCompanyMemberRequest) (*userentity.User, error) {
	var (
		u   *userentity.User
		err error
	)
	given := 0
	for _, v := range []*string{req.UserID, req.Email, req.Phone, req.Username} {
		if v != nil {
			given++
		}
	}
	if given != 1 {
		return nil, domainerr.New(constant.CodeMemberIdentityRequired)
	}
	switch {
	case req.UserID != nil:
		u, err = uc.deps.Users.FindByID(ctx, *req.UserID)
	default:
		// Build memvalidasi sesuai jenisnya, jadi phone tidak bisa dipakai mencari username, dst.
		var ids userentity.Identifiers
		if ids, err = uc.deps.Identifiers.Build(userservice.Change{Email: req.Email, Phone: req.Phone, Username: req.Username}); err != nil {
			return nil, domainerr.New(constant.CodeMemberUserNotFound)
		}
		u, err = uc.deps.Identifiers.Find(ctx, uc.deps.Users, ids.Email.Value()+ids.Phone.Value()+ids.Username.Value())
	}
	if err != nil {
		if isDomainCode(err, userconstant.CodeUserNotFound) {
			return nil, domainerr.New(constant.CodeMemberUserNotFound)
		}
		return nil, err
	}
	return u, nil
}

// searchPhone — nomor E.164 bila kata pencarian berupa nomor telepon.
func (uc *CompanyMemberUseCase) searchPhone(search *string) string {
	if search == nil {
		return ""
	}
	return uc.deps.Identifiers.NormalizePhone(*search)
}

func isPlatformAdmin(p *principal.Principal) bool { return p.IsUser() && p.IsPlatformAdmin }
