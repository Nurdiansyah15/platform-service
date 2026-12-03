package organization

import (
	"context"
	"time"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	"platform-service/internal/app/principal"
	"platform-service/internal/app/usecase/authz"
	"platform-service/internal/app/usecase/password"
	sessionrepo "platform-service/internal/domain/authsession/repository"
	authzconstant "platform-service/internal/domain/authz/constant"
	authzrepo "platform-service/internal/domain/authz/repository"
	authzservice "platform-service/internal/domain/authz/service"
	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/organization/constant"
	"platform-service/internal/domain/organization/entity"
	"platform-service/internal/domain/organization/event"
	orgrepo "platform-service/internal/domain/organization/repository"
	"platform-service/internal/domain/organization/service"
	"platform-service/internal/domain/organization/valueobject"
	solutionrepo "platform-service/internal/domain/solution/repository"
	userrepo "platform-service/internal/domain/user/repository"
	userservice "platform-service/internal/domain/user/service"
)

// OrganizationDeps dipakai bersama CompanyUseCase, CompanyMemberUseCase, dan BranchUseCase.
// SubscriptionLifecycle menjeda, melanjutkan, atau membatalkan subscription mengikuti status company.
type SubscriptionLifecycle interface {
	CompanyStatusChanged(ctx context.Context, companyID string, status valueobject.CompanyStatus, now time.Time) error
}

type OrganizationDeps struct {
	Audit port.AuditLog
	// Accounts menerbitkan aktivasi & email undangan. InvitationTTL — umur undangan.
	Accounts      AccountActivator
	InvitationTTL time.Duration
	Identifiers   userservice.Identifiers
	Tx            port.Transactor
	Outbox        port.EventOutbox
	Companies     orgrepo.CompanyRepository
	Members       orgrepo.CompanyMemberRepository
	Branches      orgrepo.BranchRepository
	Users         userrepo.UserRepository
	CompanyQuery  port.CompanyQueryReadModel
	BranchQuery   port.OrganizationQueryReadModel
	// RoleAssignments dipakai saat member dikeluarkan (assignment-nya ikut dihapus).
	RoleAssignments authzrepo.RoleAssignmentRepository
	// Sessions dipakai melepas sesi dari company saat member / company tidak lagi active.
	Sessions sessionrepo.AuthSessionRepository
	// Lifecycle menyesuaikan subscription saat status company berubah.
	Lifecycle SubscriptionLifecycle
	// Gate dipakai AccessPolicy untuk akses token service.
	Gate service.SolutionGate
	// Admin menegakkan permission platform (company.manage, member.manage, branch.manage)
	// untuk token user pada operasi tulis.
	Admin *authzservice.CompanyAdminPolicy
	// CompanyAdmin memberi company_admin (dan role turunannya) ke pembuat company.
	CompanyAdmin *authz.CompanyAdminGranter
	// Passwords dipakai saat membuat akun user dari company (CreateUser).
	Passwords *password.Manager
	Solutions solutionrepo.SolutionRepository
	// SolutionBranches mengelola cabang aktif solution ber-batas cabang (cabang baru / dihapus ikut menyesuaikan).
	SolutionBranches SolutionBranchManager
}

type CompanyUseCase struct {
	deps   OrganizationDeps
	access *service.AccessPolicy
	now    func() time.Time
}

func NewCompanyUseCase(deps OrganizationDeps) *CompanyUseCase {
	return &CompanyUseCase{deps: deps, access: service.NewAccessPolicy(deps.Members, deps.Companies, deps.Gate), now: time.Now}
}

// Create membuat company baru. Pembuat non-admin otomatis menjadi member active dengan role
// company_admin (permission platform penuh); platform admin tidak (admin membuat company
// untuk pelanggan lalu menambah member dan memberi company_admin ke member pertama).
//
// Required — auth: user | scope: -
func (uc *CompanyUseCase) Create(ctx context.Context, actor *principal.Principal, req dto.CreateCompanyRequest) (*dto.CompanyResponse, error) {
	now := uc.now()
	c, err := entity.NewCompany(req.Name, req.Slug, now)
	if err != nil {
		return nil, mapCompanyDomainError(err)
	}

	if err := c.SetTimezone(req.Timezone, now); err != nil {
		return nil, mapCompanyDomainError(err)
	}

	err = uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		if err := uc.deps.Companies.Save(ctx, c); err != nil {
			return err
		}
		if err := uc.deps.Outbox.Append(ctx, companyEvent(event.TypeCompanyCreated, c)); err != nil {
			return err
		}
		if actor.IsPlatformAdmin {
			return nil
		}
		m, err := entity.NewCompanyMember(c.ID, actor.UserID, "", now)
		if err != nil {
			return err
		}
		if err := uc.deps.Members.Save(ctx, m); err != nil {
			return err
		}
		if err := uc.deps.Outbox.Append(ctx, memberAddedEvent(m)); err != nil {
			return err
		}
		return uc.deps.CompanyAdmin.GrantCompanyAdmin(ctx, c.ID, actor.UserID, now)
	})
	if err != nil {
		return nil, mapCompanyDomainError(err)
	}

	resp := toCompanyResponse(c)
	return &resp, nil
}

// List menampilkan company: platform admin melihat semua, user lain hanya company
// tempat ia member active. Endpoint pemilihan company — boleh dipanggil tanpa cid.
//
// Required — auth: user | scope: -
func (uc *CompanyUseCase) List(ctx context.Context, actor *principal.Principal, req dto.ListCompanyQuery) ([]dto.CompanyResponse, dto.Meta, error) {
	q := port.CompanyListReadQuery{Status: req.Status, Search: req.Search, PaginationParams: req.PaginationParams}
	if !actor.IsPlatformAdmin {
		q.MemberUserID = &actor.UserID
	}
	items, meta, err := uc.deps.CompanyQuery.ListCompanies(ctx, q)
	if err != nil {
		return nil, dto.Meta{}, mapCompanyDomainError(err)
	}
	out := make([]dto.CompanyResponse, 0, len(items))
	for _, it := range items {
		out = append(out, dto.CompanyResponse{
			ID: it.ID, Name: it.Name, Slug: it.Slug, Status: it.Status, CreatedAt: it.CreatedAt, UpdatedAt: it.UpdatedAt,
			Timezone: it.Timezone, MemberCount: it.MemberCount,
		})
	}
	return out, meta, nil
}

// Get mengambil detail company.
//
// Required — auth: user (platform admin, atau member active dengan cid = companyId) | scope: -
func (uc *CompanyUseCase) Get(ctx context.Context, actor *principal.Principal, companyID string) (*dto.CompanyResponse, error) {
	if err := uc.access.EnsureCanAccess(ctx, accessorOf(actor).WithoutGate(), companyID); err != nil {
		return nil, mapCompanyDomainError(err)
	}
	c, err := uc.deps.Companies.FindByID(ctx, companyID)
	if err != nil {
		return nil, mapCompanyDomainError(err)
	}
	resp := toCompanyResponse(c)
	return &resp, nil
}

// Summary menampilkan ringkasan jumlah data company untuk dashboard.
//
// Required — auth: user (platform admin, atau member active dengan cid = companyId) atau service | scope: users:read
func (uc *CompanyUseCase) Summary(ctx context.Context, actor *principal.Principal, companyID string) (*dto.CompanySummaryResponse, error) {
	if _, err := accessibleCompany(ctx, uc.access, uc.deps.Companies, actor, companyID); err != nil {
		return nil, err
	}
	s, err := uc.deps.CompanyQuery.Summary(ctx, companyID)
	if err != nil {
		return nil, mapCompanyDomainError(err)
	}
	return s, nil
}

// Update mengubah nama / slug company; status hanya boleh diubah platform admin.
//
// Required — auth: user (platform admin, atau member dengan permission company.manage) atau service | scope: org:write
func (uc *CompanyUseCase) Update(ctx context.Context, actor *principal.Principal, companyID string, req dto.UpdateCompanyRequest) (*dto.CompanyResponse, error) {
	isPlatformAdmin := actor.IsUser() && actor.IsPlatformAdmin
	if req.Status != nil && !isPlatformAdmin {
		return nil, mapCompanyDomainError(domainerr.New(constant.CodeCompanyStatusForbidden))
	}
	c, err := accessibleCompany(ctx, uc.access, uc.deps.Companies, actor, companyID)
	if err != nil {
		return nil, err
	}
	if err := ensurePermission(ctx, uc.deps.Admin, actor, companyID, authzconstant.PermCompanyManage, authzservice.CompanyScope(companyID)); err != nil {
		return nil, err
	}

	now := uc.now()
	err = uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		// Dikunci lalu dimuat ulang: subscription mengikuti status, jadi perubahan bersamaan tidak boleh
		// saling menimpa.
		if err := uc.deps.Companies.Lock(ctx, companyID); err != nil {
			return err
		}
		if c, err = uc.deps.Companies.FindByID(ctx, companyID); err != nil {
			return err
		}
		if err := c.Update(req.Name, req.Slug, now); err != nil {
			return err
		}
		statusChanged := false
		if req.Status != nil {
			if statusChanged, err = c.ChangeStatus(*req.Status, now); err != nil {
				return err
			}
		}
		if err := c.SetTimezone(req.Timezone, now); err != nil {
			return err
		}
		if err := uc.deps.Companies.Save(ctx, c); err != nil {
			return err
		}
		if !c.IsActive() {
			if err := uc.deps.Sessions.DetachCompany(ctx, c.ID, nil); err != nil {
				return err
			}
		}
		if statusChanged {
			if err := uc.deps.Lifecycle.CompanyStatusChanged(ctx, c.ID, c.Status, now); err != nil {
				return err
			}
		}
		return uc.deps.Outbox.Append(ctx, companyEvent(event.TypeCompanyUpdated, c))
	})
	if err != nil {
		return nil, mapCompanyDomainError(err)
	}

	resp := toCompanyResponse(c)
	return &resp, nil
}

func companyEvent(eventType string, c *entity.Company) port.OutboxEvent {
	companyID := c.ID
	return port.OutboxEvent{
		EventType: eventType,
		CompanyID: &companyID,
		Payload: event.CompanyPayload{
			ID: c.ID, Slug: c.Slug.Value(), Name: c.Name, Status: c.Status.String(), Timezone: c.Timezone, UpdatedAt: c.UpdatedAt,
		},
		OccurredAt: c.UpdatedAt,
	}
}

func memberAddedEvent(m *entity.CompanyMember) port.OutboxEvent {
	return memberEvent(event.TypeCompanyMemberAdded, m, m.JoinedAt)
}

func memberEvent(eventType string, m *entity.CompanyMember, at time.Time) port.OutboxEvent {
	companyID := m.CompanyID
	return port.OutboxEvent{
		EventType: eventType,
		CompanyID: &companyID,
		Payload: event.CompanyMemberPayload{
			CompanyID: m.CompanyID, UserID: m.UserID, Status: m.Status.String(), JoinedAt: m.JoinedAt,
		},
		OccurredAt: at,
	}
}
